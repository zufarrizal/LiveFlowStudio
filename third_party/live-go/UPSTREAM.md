# Vendored live-go dependency

This directory is a source snapshot of `github.com/PirateTok/live-go` used by LiveFlow Studio.

- Upstream commit: `6697c56ac4809c581d075b2d0aeb70a6fb55e108`
- Upstream repository: <https://github.com/PirateTok/live-go>
- License: 0BSD, reproduced in `LICENSE`

The LiveFlow Studio snapshot contains local compatibility and reliability changes in:

- `auth/ttwid.go`
- `client.go`
- `connection/wss.go`
- `events/router.go`
- `events/types.go`
- `http/api.go`

Do not replace this directory with an arbitrary upstream version. Compare and port the local changes, run the dependency tests, then run all LiveFlow Studio tests before updating the pinned snapshot.

