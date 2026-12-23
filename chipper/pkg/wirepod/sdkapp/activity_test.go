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
