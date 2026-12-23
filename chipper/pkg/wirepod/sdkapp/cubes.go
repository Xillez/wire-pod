package sdkapp

// Fork addition (Xillez/wire-pod): cube endpoints. Vector's API has these; upstream
// wire-pod does not expose them over HTTP. See FORK.md.
//
//   GET /api-sdk/cubes_available      -> {"factory_ids": [...]}   cubes he can hear nearby
//   GET /api-sdk/connect_cube         -> {"success": b, "factory_id": "..."}
//   GET /api-sdk/disconnect_cube      -> success
//   GET /api-sdk/forget_cube          -> success   clears his preferred (paired) cube
//   GET /api-sdk/set_preferred_cube?factory_id=... -> success
//   GET /api-sdk/flash_cube_lights    -> success   needs a connected cube
//
// Errors follow wire-pod's convention: HTTP 200 with an "error: ..." body.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
)

// Cube requests involve a Bluetooth scan or connection on Vector's side - give them time.
const cubeRequestTimeout = 30 * time.Second

// A cube's factory ID is its Bluetooth address, e.g. "c4:2a:7f:10:3b:9e".
var factoryIDPattern = regexp.MustCompile(`^[0-9A-Fa-f]{2}(:[0-9A-Fa-f]{2}){5}$`)

func isCubePath(path string) bool {
	switch strings.TrimPrefix(path, "/api-sdk/") {
	case "cubes_available", "connect_cube", "disconnect_cube", "forget_cube",
		"set_preferred_cube", "flash_cube_lights":
		return true
	}
	return false
}

func handleCube(w http.ResponseWriter, r *http.Request, robot *Robot) {
	ctx, cancel := context.WithTimeout(robot.Ctx, cubeRequestTimeout)
	defer cancel()
	conn := robot.Vector.Conn

	writeErr := func(err error) { fmt.Fprint(w, "error: "+err.Error()) }
	writeJSON := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}

	switch strings.TrimPrefix(r.URL.Path, "/api-sdk/") {
	case "cubes_available":
		resp, err := conn.CubesAvailable(ctx, &vectorpb.CubesAvailableRequest{})
		if err == nil {
			err = checkStatus("cubes available", resp.GetStatus())
		}
		if err != nil {
			writeErr(err)
			return
		}
		ids := resp.GetFactoryIds()
		if ids == nil {
			ids = []string{}
		}
		writeJSON(map[string]any{"factory_ids": ids})

	case "connect_cube":
		resp, err := conn.ConnectCube(ctx, &vectorpb.ConnectCubeRequest{})
		if err == nil {
			err = checkStatus("connect cube", resp.GetStatus())
		}
		if err != nil {
			writeErr(err)
			return
		}
		writeJSON(map[string]any{"success": resp.GetSuccess(), "factory_id": resp.GetFactoryId()})

	case "disconnect_cube":
		resp, err := conn.DisconnectCube(ctx, &vectorpb.DisconnectCubeRequest{})
		if err == nil {
			err = checkStatus("disconnect cube", resp.GetStatus())
		}
		respond(w, err)

	case "forget_cube":
		resp, err := conn.ForgetPreferredCube(ctx, &vectorpb.ForgetPreferredCubeRequest{})
		if err == nil {
			err = checkStatus("forget cube", resp.GetStatus())
		}
		respond(w, err)

	case "set_preferred_cube":
		id := r.FormValue("factory_id")
		if !factoryIDPattern.MatchString(id) {
			writeErr(fmt.Errorf("factory_id must look like aa:bb:cc:dd:ee:ff"))
			return
		}
		resp, err := conn.SetPreferredCube(ctx, &vectorpb.SetPreferredCubeRequest{FactoryId: id})
		if err == nil {
			err = checkStatus("set preferred cube", resp.GetStatus())
		}
		respond(w, err)

	case "flash_cube_lights":
		resp, err := conn.FlashCubeLights(ctx, &vectorpb.FlashCubeLightsRequest{})
		if err == nil {
			err = checkStatus("flash cube lights", resp.GetStatus())
		}
		respond(w, err)
	}
}

func respond(w http.ResponseWriter, err error) {
	if err != nil {
		fmt.Fprint(w, "error: "+err.Error())
		return
	}
	fmt.Fprint(w, "success")
}
