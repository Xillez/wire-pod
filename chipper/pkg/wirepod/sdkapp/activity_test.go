package sdkapp

import (
	"reflect"
	"testing"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
)

func TestStatusFlags(t *testing.T) {
	if got := statusFlags(0); len(got) != 0 || got == nil {
		t.Errorf("no bits: got %#v, want an empty (non-nil) list", got)
	}
	status := uint32(vectorpb.RobotStatus_ROBOT_STATUS_IS_ON_CHARGER |
		vectorpb.RobotStatus_ROBOT_STATUS_IS_CHARGING |
		vectorpb.RobotStatus_ROBOT_STATUS_IS_ANIMATING |
		vectorpb.RobotStatus_ROBOT_STATUS_HEAD_IN_POS) // not reported
	want := []string{"animating", "on_charger", "charging"}
	if got := statusFlags(status); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestStatusFlagsBatteryBits(t *testing.T) {
	// Seen live on the charger after his charge window: moving, animating, battery
	// disconnected, on charger, motion detected.
	want := []string{"moving", "animating", "on_charger", "battery_disconnected"}
	if got := statusFlags(0x21841); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := statusFlags(0x40000); !reflect.DeepEqual(got, []string{"battery_overheated"}) {
		t.Errorf("overheated: got %v", got)
	}
}
