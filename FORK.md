# This fork

`Xillez/wire-pod` is [kercre123/wire-pod](https://github.com/kercre123/wire-pod) plus what the
**Vector Platform Tools** desktop app and our Raspberry Pi setup need. Everything else is
upstream, unchanged.

## Differences from upstream

- **Deployment** (`compose.yaml`, `dockerfile`): host networking, the built-in Bluetooth API
  (`inbuiltble` build tag, NET_ADMIN/NET_RAW), and a read-only mount serving firmware images.
- **Image name** `wire-pod-xillez:main`, built locally - so a `docker compose pull` cannot
  replace it with the stock image.
- **`say_text` that works** (`sdkapp/controlled.go`): takes behaviour control, waits for
  Vector to grant it, speaks, releases - and reports Vector's real answer. Upstream sends
  SayText without control (Vector ignores it) and always answers `success`. If control is
  already held (the Control page takes it while open), it speaks without touching that hold.
  Optional `duration_scalar` (0.5-3, 1 = normal, higher = slower) for slower speech.
- **Cube endpoints** (`sdkapp/cubes.go`): `cubes_available`, `connect_cube`,
  `disconnect_cube`, `forget_cube`, `set_preferred_cube?factory_id=`, `flash_cube_lights`.
  Vector's API has them; upstream exposes none over HTTP.
- **`get_activity`** (`sdkapp/activity.go`): what Vector is doing now - status flags from his
  latest `RobotState` (moving, animating, picked up, on charger, and the two bits the proto
  doesn't name: `battery_disconnected` and `battery_overheated`...) and whether he is
  listening after "Hey Vector". Its own event stream, opened on first request and closed after
  60 s without one; wire-pod's stimulation stream is untouched.
- **`tools/eventcheck`**: a standalone test client, not part of the server. It talks to
  Vector's gateway with the stock SDK protos and prints fields they don't know (unknown
  fields), to check that our WireOS fork's new fields get through. It reads the address and
  token from `botSdkInfo.json` and never prints the token. On the Pi, cross-build it
  (`CGO_ENABLED=0 GOARCH=arm64 go build ./tools/eventcheck`) and run it in the wire-pod image
  with `--entrypoint`, mounting the data volume read-only:
  `eventcheck -info /data/chipper/jdocs/botSdkInfo.json battery|stream [-white|-black list]`.

Changes to upstream files are kept to small hooks (`server.go`), so merges stay easy.

## Following upstream

```bash
git fetch upstream
git merge upstream/main      # resolve, then rebuild: docker compose build
```

## Deploying on the Pi

Keep the previous image tagged as a rollback before rebuilding, e.g.
`docker tag wire-pod-xillez:main wire-pod-xillez:rollback`, then `docker compose build &&
docker compose up -d`. To roll back, retag the rollback image as `:main` and `up -d` again.
