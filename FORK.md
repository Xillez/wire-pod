# This fork

`Xillez/wire-pod` is [kercre123/wire-pod](https://github.com/kercre123/wire-pod) plus what the
**Vector Platform Tools** desktop app and our Raspberry Pi setup need. Everything else is
upstream, unchanged.

## Differences from upstream

- **Deployment** (`compose.yaml`, `dockerfile`): host networking, the built-in Bluetooth API
  (`inbuiltble` build tag, NET_ADMIN/NET_RAW), and a read-only mount serving firmware images.
- **Image name** `wire-pod-xillez:main`, built locally - so a `docker compose pull` cannot
  replace it with the stock image.

## Following upstream

```bash
git fetch upstream
git merge upstream/main      # resolve, then rebuild: docker compose build
```

## Deploying on the Pi

Keep the previous image tagged as a rollback before rebuilding, e.g.
`docker tag wire-pod-xillez:main wire-pod-xillez:rollback`, then `docker compose build &&
docker compose up -d`. To roll back, retag the rollback image as `:main` and `up -d` again.
