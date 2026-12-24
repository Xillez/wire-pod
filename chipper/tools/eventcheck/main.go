// eventcheck talks to Vector's gateway directly with the stock SDK protos and
// prints anything the stock protos don't know about (unknown fields), so we can
// check that new fields from our WireOS fork survive the gateway.
//
// It reads the robot's address and token from wire-pod's botSdkInfo.json and
// never prints the token.
//
//	eventcheck -info /data/jdocs/botSdkInfo.json battery
//	eventcheck -info ... -white cube_battery -for 60s stream
//	eventcheck -info ... -black robot_state,time_stamped_status stream
//	eventcheck -info ... stream            (no filter)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vector"
	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"google.golang.org/protobuf/encoding/protowire"
)

type robotInfo struct {
	Esn       string `json:"esn"`
	IPAddress string `json:"ip_address"`
	GUID      string `json:"guid"`
}

type infoStore struct {
	Robots []robotInfo `json:"robots"`
}

func main() {
	infoPath := flag.String("info", "./jdocs/botSdkInfo.json", "path to wire-pod's botSdkInfo.json")
	esn := flag.String("esn", "", "robot serial (default: the only/first robot in the info file)")
	white := flag.String("white", "", "stream: comma-separated event whitelist, e.g. cube_battery")
	black := flag.String("black", "", "stream: comma-separated event blacklist")
	runFor := flag.Duration("for", 60*time.Second, "stream: how long to listen")
	all := flag.Bool("all", false, "stream: print every event, not just cube_battery and unknown ones")
	status := flag.Bool("status", false, "stream: print RobotState's raw status bits whenever they change")
	flag.Parse()

	if *white != "" && *black != "" {
		log.Fatal("use -white or -black, not both")
	}

	robot, err := loadRobot(*infoPath, *esn)
	if err != nil {
		log.Fatal(err)
	}
	v, err := vector.New(vector.WithTarget(robot.IPAddress+":443"), vector.WithToken(robot.GUID))
	if err != nil {
		log.Fatalf("connect: %v", err)
	}

	ctx := context.Background()
	printVersion(ctx, v)

	switch flag.Arg(0) {
	case "battery":
		err = battery(ctx, v)
	case "stream":
		err = stream(ctx, v, *white, *black, *runFor, *all, *status)
	default:
		err = errors.New("usage: eventcheck [flags] battery|stream")
	}
	if err != nil {
		log.Fatal(err)
	}
}

func loadRobot(path, esn string) (robotInfo, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return robotInfo{}, fmt.Errorf("read bot info: %w", err)
	}
	var store infoStore
	if err := json.Unmarshal(raw, &store); err != nil {
		return robotInfo{}, fmt.Errorf("parse bot info: %w", err)
	}
	for _, r := range store.Robots {
		if (esn == "" || r.Esn == esn) && r.IPAddress != "" && r.GUID != "" {
			return r, nil
		}
	}
	return robotInfo{}, errors.New("no robot with an address and token in the bot info file")
}

func printVersion(ctx context.Context, v *vector.Vector) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := v.Conn.VersionState(ctx, &vectorpb.VersionStateRequest{})
	if err != nil {
		fmt.Printf("version: error: %v\n", err)
		return
	}
	fmt.Printf("version: os=%q engine_build=%q\n", resp.GetOsVersion(), resp.GetEngineBuildId())
}

// Step 1 of the FORK.md test: the BatteryState RPC.
func battery(ctx context.Context, v *vector.Vector) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	resp, err := v.Conn.BatteryState(ctx, &vectorpb.BatteryStateRequest{})
	if err != nil {
		return fmt.Errorf("BatteryState: %w", err)
	}
	cb := resp.GetCubeBattery()
	if cb == nil {
		fmt.Println("battery: no cube_battery in the response (has a cube connected and sent a voltage reading?)")
		return nil
	}
	printCubeBattery("battery", cb)
	return nil
}

// Step 2 of the FORK.md test: the CubeBattery broadcast through EventStream.
func stream(ctx context.Context, v *vector.Vector, white, black string, runFor time.Duration, all, status bool) error {
	req := &vectorpb.EventRequest{ConnectionId: fmt.Sprintf("eventcheck-%d", time.Now().Unix())}
	filter := "none"
	switch {
	case white != "":
		req.ListType = &vectorpb.EventRequest_WhiteList{WhiteList: &vectorpb.FilterList{List: splitList(white)}}
		filter = "whitelist " + white
	case black != "":
		req.ListType = &vectorpb.EventRequest_BlackList{BlackList: &vectorpb.FilterList{List: splitList(black)}}
		filter = "blacklist " + black
	}
	fmt.Printf("stream: filter=%s for=%s\n", filter, runFor)

	ctx, cancel := context.WithTimeout(ctx, runFor)
	defer cancel()
	s, err := v.Conn.EventStream(ctx, req)
	if err != nil {
		return fmt.Errorf("EventStream: %w", err)
	}

	counts := map[string]int{}
	lastStatus := int64(-1)
	defer func() { fmt.Printf("stream: event counts %v\n", counts) }()
	for {
		resp, err := s.Recv()
		if errors.Is(err, io.EOF) || ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return fmt.Errorf("stream ended: %w", err)
		}
		ev := resp.GetEvent()
		if ev == nil {
			counts["(no event)"]++
			continue
		}
		name := eventName(ev)
		counts[name]++
		stamp := time.Now().Format("15:04:05.000")
		switch {
		case ev.GetCubeBattery() != nil:
			printCubeBattery(stamp+" event", ev.GetCubeBattery())
		case status && ev.GetRobotState() != nil:
			if st := int64(ev.GetRobotState().GetStatus()); st != lastStatus {
				fmt.Printf("%s event: robot_state status=0x%05x\n", stamp, st)
				lastStatus = st
			}
		case ev.GetEventType() == nil:
			// A top-level event type the stock protos don't know.
			fmt.Printf("%s event: UNKNOWN type, unknown fields: %s\n", stamp, describeUnknown(ev.ProtoReflect().GetUnknown()))
		case all:
			fmt.Printf("%s event: %s\n", stamp, name)
		}
	}
}

func eventName(ev *vectorpb.Event) string {
	if ev.GetEventType() == nil {
		return "(unknown)"
	}
	// e.g. *vectorpb.Event_CubeBattery -> the oneof field name from the descriptor.
	oneof := ev.ProtoReflect().Descriptor().Oneofs().ByName("event_type")
	if fd := ev.ProtoReflect().WhichOneof(oneof); fd != nil {
		return string(fd.Name())
	}
	return "(unknown)"
}

func printCubeBattery(prefix string, cb *vectorpb.CubeBattery) {
	fmt.Printf("%s: cube_battery level=%s factory_id=%s volts=%.3f since_reading=%.1fs | unknown fields: %s\n",
		prefix, cb.GetLevel(), redact(cb.GetFactoryId()), cb.GetBatteryVolts(), cb.GetTimeSinceLastReadingSec(),
		describeUnknown(cb.ProtoReflect().GetUnknown()))
}

// describeUnknown decodes raw unknown-field bytes into "field=value" pairs.
func describeUnknown(b []byte) string {
	if len(b) == 0 {
		return "none"
	}
	var parts []string
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return strings.Join(append(parts, fmt.Sprintf("(bad tag: %v)", protowire.ParseError(n))), " ")
		}
		b = b[n:]
		var val string
		switch typ {
		case protowire.VarintType:
			x, m := protowire.ConsumeVarint(b)
			n, val = m, fmt.Sprintf("%d", x)
		case protowire.Fixed32Type:
			x, m := protowire.ConsumeFixed32(b)
			n, val = m, fmt.Sprintf("0x%08x", x)
		case protowire.Fixed64Type:
			x, m := protowire.ConsumeFixed64(b)
			n, val = m, fmt.Sprintf("0x%016x", x)
		case protowire.BytesType:
			x, m := protowire.ConsumeBytes(b)
			n, val = m, fmt.Sprintf("bytes[%d]", len(x))
		default:
			n = protowire.ConsumeFieldValue(num, typ, b)
			val = fmt.Sprintf("wiretype %d", typ)
		}
		if n < 0 {
			return strings.Join(append(parts, fmt.Sprintf("(bad value for field %d)", num)), " ")
		}
		b = b[n:]
		parts = append(parts, fmt.Sprintf("%d=%s", num, val))
	}
	return strings.Join(parts, " ")
}

// redact keeps output shareable: cube factory IDs identify the cube.
func redact(id string) string {
	if len(id) <= 5 {
		return id
	}
	return "…" + id[len(id)-5:]
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
