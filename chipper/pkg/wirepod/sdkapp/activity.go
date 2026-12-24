package sdkapp

// Fork addition (Xillez/wire-pod): what Vector is doing right now. See FORK.md.
//
//   GET /api-sdk/get_activity -> {
//     "flags": ["moving", "animating", ...],  from his latest RobotState (see activityFlags)
//     "listening": b,                          between "Hey Vector" and the end of the request
//     "heard_at": ms | null,                   when he last heard "Hey Vector"
//     "updated_at": ms | null                  when his state last arrived; null = none yet
//   }
//
// The first request opens an event stream to Vector and waits briefly for his first state.
// The stream stays open while requests keep coming and closes after activityIdleTimeout
// without one, so nothing runs when no one is looking. It is separate from wire-pod's own
// stimulation stream (begin_event_stream), which it leaves alone.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

const (
	activityIdleTimeout  = 60 * time.Second
	activityFirstWait    = 3 * time.Second
	activityConnectionID = "wirepod-activity"
)

// Status bits worth telling someone about, in RobotState.Status order.
var activityFlags = []struct {
	bit  vectorpb.RobotStatus
	name string
}{
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_MOVING, "moving"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_CARRYING_BLOCK, "carrying_cube"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_PICKING_OR_PLACING, "picking_or_placing"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_PICKED_UP, "picked_up"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_BUTTON_PRESSED, "button_pressed"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_FALLING, "falling"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_ANIMATING, "animating"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_PATHING, "pathing"},
	{vectorpb.RobotStatus_ROBOT_STATUS_CALM_POWER_MODE, "calm_power_mode"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_ON_CHARGER, "on_charger"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_CHARGING, "charging"},
	{vectorpb.RobotStatus_ROBOT_STATUS_CLIFF_DETECTED, "cliff_detected"},
	{vectorpb.RobotStatus_ROBOT_STATUS_IS_BEING_HELD, "being_held"},
	// Sent by the engine but missing from the public proto (CLAD RobotStatusFlag values).
	// battery_disconnected: syscon disconnected the battery on the charger after its charge
	// window (or to cool it); he runs on charger power and the reported voltage is stale.
	{robotStatusBatteryDisconnected, "battery_disconnected"},
	{robotStatusBatteryOverheated, "battery_overheated"},
}

// CLAD RobotStatusFlag bits (robot/clad/src/clad/types/robotStatusAndActions.clad in
// wire-os-victor) that the engine copies into RobotState.status but the proto doesn't name.
const (
	robotStatusBatteryDisconnected vectorpb.RobotStatus = 0x800
	robotStatusBatteryOverheated   vectorpb.RobotStatus = 0x40000
)

func statusFlags(status uint32) []string {
	flags := []string{}
	for _, f := range activityFlags {
		if status&uint32(f.bit) != 0 {
			flags = append(flags, f.name)
		}
	}
	return flags
}

// activityWatch is one robot's activity stream and the latest it has seen.
type activityWatch struct {
	mu        sync.Mutex
	status    uint32
	updatedAt time.Time
	listening bool
	heardAt   time.Time
	lastAsked time.Time
	first     chan struct{} // closed when the first state arrives, or the stream ends
	firstOnce sync.Once
}

func (a *activityWatch) markFirst() { a.firstOnce.Do(func() { close(a.first) }) }

// Keyed by *Robot rather than serial: a reconnect makes a new Robot, and with it a new stream.
var (
	activityMu      sync.Mutex
	activityWatches = map[*Robot]*activityWatch{}
)

// watchActivity returns the robot's activity watch, starting its stream if needed.
func watchActivity(robot *Robot) *activityWatch {
	activityMu.Lock()
	defer activityMu.Unlock()
	if a, ok := activityWatches[robot]; ok {
		a.mu.Lock()
		a.lastAsked = time.Now()
		a.mu.Unlock()
		return a
	}
	a := &activityWatch{lastAsked: time.Now(), first: make(chan struct{})}
	activityWatches[robot] = a
	go a.run(robot)
	return a
}

func (a *activityWatch) run(robot *Robot) {
	ctx, cancel := context.WithCancel(robot.Ctx)
	defer func() {
		cancel()
		a.markFirst()
		activityMu.Lock()
		if activityWatches[robot] == a {
			delete(activityWatches, robot)
		}
		activityMu.Unlock()
	}()

	// Close the stream once no one has asked for a while.
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.mu.Lock()
				idle := time.Since(a.lastAsked) >= activityIdleTimeout
				a.mu.Unlock()
				if idle {
					cancel()
					return
				}
			}
		}
	}()

	client, err := robot.Vector.Conn.EventStream(ctx, &vectorpb.EventRequest{
		ListType: &vectorpb.EventRequest_WhiteList{
			WhiteList: &vectorpb.FilterList{List: []string{"robot_state", "wake_word"}},
		},
		ConnectionId: activityConnectionID,
	})
	if err != nil {
		logger.Println("Activity stream error: ", err)
		return
	}
	for {
		resp, err := client.Recv()
		if err != nil {
			return
		}
		ev := resp.GetEvent()
		now := time.Now()
		a.mu.Lock()
		if s := ev.GetRobotState(); s != nil {
			a.status = s.GetStatus()
			a.updatedAt = now
			a.mu.Unlock()
			a.markFirst()
			continue
		}
		if w := ev.GetWakeWord(); w != nil {
			if w.GetWakeWordBegin() != nil {
				a.listening = true
				a.heardAt = now
			} else if w.GetWakeWordEnd() != nil {
				a.listening = false
			}
		}
		a.mu.Unlock()
	}
}

func unixMillisOrNil(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UnixMilli()
}

func activityHandler(w http.ResponseWriter, r *http.Request, robot *Robot) {
	a := watchActivity(robot)
	select {
	case <-a.first:
	case <-time.After(activityFirstWait):
	case <-r.Context().Done():
		return
	}

	a.mu.Lock()
	body := map[string]any{
		"flags":      statusFlags(a.status),
		"listening":  a.listening,
		"heard_at":   unixMillisOrNil(a.heardAt),
		"updated_at": unixMillisOrNil(a.updatedAt),
	}
	a.mu.Unlock()

	if body["updated_at"] == nil {
		fmt.Fprint(w, "error: no state from Vector yet")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}
