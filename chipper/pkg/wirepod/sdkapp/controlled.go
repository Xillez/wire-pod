package sdkapp

// Fork addition (Xillez/wire-pod): run a single SDK request with behaviour control, and
// report Vector's actual answer. See FORK.md.

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
)

// controlGrantTimeout bounds the wait for Vector to grant control. He normally answers
// within a second; asleep on the charger it can take a moment longer.
const controlGrantTimeout = 8 * time.Second

// runWithBehaviorControl runs fn while holding behaviour control, which some requests
// (SayText among them) need - Vector silently ignores them otherwise.
//
// Unlike assumeBehaviorControl it waits for Vector's ControlGrantedResponse before running
// fn, and releases control as soon as fn returns. If control is already held - wire-pod's
// Control page takes it while open - fn just runs; that hold is left alone.
func runWithBehaviorControl(ctx context.Context, robot *Robot, fn func(context.Context) error) error {
	if robot.bc.running() {
		return fn(ctx)
	}

	streamCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stream, err := robot.Vector.Conn.BehaviorControl(streamCtx)
	if err != nil {
		return fmt.Errorf("behaviour control: %w", err)
	}
	err = stream.Send(&vectorpb.BehaviorControlRequest{
		RequestType: &vectorpb.BehaviorControlRequest_ControlRequest{
			ControlRequest: &vectorpb.ControlRequest{Priority: vectorpb.ControlRequest_DEFAULT},
		},
	})
	if err != nil {
		return fmt.Errorf("behaviour control: %w", err)
	}

	// The first meaningful answer decides; later ones are dropped (non-blocking send), and
	// the reader ends when the stream is cancelled on return.
	granted := make(chan error, 1)
	report := func(err error) {
		select {
		case granted <- err:
		default:
		}
	}
	go func() {
		for {
			resp, err := stream.Recv()
			if err != nil {
				report(fmt.Errorf("behaviour control: %w", err))
				return
			}
			switch resp.ResponseType.(type) {
			case *vectorpb.BehaviorControlResponse_ControlGrantedResponse:
				report(nil)
			case *vectorpb.BehaviorControlResponse_ControlLostEvent,
				*vectorpb.BehaviorControlResponse_ReservedControlLostEvent:
				report(errors.New("Vector did not give up control (he may be busy with something)"))
			}
		}
	}()

	select {
	case err := <-granted:
		if err != nil {
			return err
		}
	case <-time.After(controlGrantTimeout):
		return errors.New("Vector did not grant control in time")
	case <-ctx.Done():
		return ctx.Err()
	}

	defer func() {
		_ = stream.Send(&vectorpb.BehaviorControlRequest{
			RequestType: &vectorpb.BehaviorControlRequest_ControlRelease{
				ControlRelease: &vectorpb.ControlRelease{},
			},
		})
	}()
	return fn(streamCtx)
}

// checkStatus turns Vector's ResponseStatus into an error. Codes below 100 are progress
// or success (RESPONSE_RECEIVED, REQUEST_PROCESSING, OK); 100 and up are failures.
func checkStatus(what string, s *vectorpb.ResponseStatus) error {
	if s == nil {
		return nil
	}
	if s.Code >= vectorpb.ResponseStatus_FORBIDDEN {
		return fmt.Errorf("%s: Vector answered %s", what, s.Code)
	}
	return nil
}

// Speech speed, as Vector takes it: a duration scale where 1 is normal and higher is
// slower (2 = twice as long). Limited to a range that still sounds like speech.
const (
	minDurationScalar = 0.5
	maxDurationScalar = 3.0
)

// parseDurationScalar reads the optional duration_scalar parameter: empty means normal speed.
func parseDurationScalar(raw string) (float32, error) {
	if raw == "" {
		return 1, nil
	}
	v, err := strconv.ParseFloat(raw, 32)
	// Written as "not within" so NaN, which fails every comparison, is rejected too.
	if err != nil || !(v >= minDurationScalar && v <= maxDurationScalar) {
		return 0, fmt.Errorf("duration_scalar must be a number from %g to %g", minDurationScalar, maxDurationScalar)
	}
	return float32(v), nil
}

// sayText makes Vector speak, holding control for the duration, and returns Vector's real
// answer - upstream's handler discards it and always reports success.
func sayText(ctx context.Context, robot *Robot, text string, durationScalar float32) error {
	return runWithBehaviorControl(ctx, robot, func(c context.Context) error {
		resp, err := robot.Vector.Conn.SayText(c, &vectorpb.SayTextRequest{
			DurationScalar: durationScalar,
			UseVectorVoice: true,
			Text:           text,
		})
		if err != nil {
			return err
		}
		return checkStatus("say", resp.GetStatus())
	})
}
