# Remove embedded cri-dockerd

Date: 2026-12-23

## Status

Accepted

## Context

Since Kubernetes 1.24 dropped dockershim, K3s embeds cri-dockerd so the `--docker` flag keeps working, see [Package cri-dockerd to replace dockershim](cri-dockerd.md).
Until v1.38 the `--docker` flag was not deprecated, it was only marked as experimental. As the first step of this removal we deprecated it in v1.38: the flag help now says it will be removed in v1.39, and the agent logs a warning when it is used.

Keeping cri-dockerd embedded has a cost that goes beyond the binary size:

- We maintain a fork in `github.com/k3s-io/cri-dockerd`. When a Kubernetes minor changes something in the CRI side that cri-dockerd depends on, we normally need to update the fork, tag it and do a release before the K3s bump can build. It is one more repo listed in `docs/release/kubernetes-upgrade.md` for this reason.
- cri-dockerd needs the Docker v25 client, so `go.mod` has `replace` directives pinning `github.com/docker/docker` to a `v25.0.15` pseudo-version and `github.com/docker/go-connections` to `v0.6.0`. Everything else in the module graph (containerd, go-containerregistry, nix-snapshotter and K3s itself) wants `docker/docker v28.5.2`, so we end up shipping a Docker module branch that is already end of life.

Users that want Docker as the runtime don't need the embedded copy. cri-dockerd is released upstream with packages and systemd units, and K3s can already talk to any CRI socket with `--container-runtime-endpoint`.

### Binary size

Both builds were done with `make binary` on linux/amd64, one from master and the other from the same commit with cri-dockerd removed:

| | With cri-dockerd | Without cri-dockerd | Difference |
|---|---|---|---|
| `dist/artifacts/k3s` | 79.02 MiB | 78.58 MiB | -0.44 MiB |
| `bin/k3s` | 236.50 MiB | 235.01 MiB | -1.49 MiB |

The removal drops 54 Go packages from `cmd/server`: cri-dockerd itself, the Docker client and API types, `go-connections` and some small transitive deps (`go-restful` v2, `armon/circbuf`, `blang/semver`, `morikuni/aec`, `ebtables`, `procfs`).
The size gain is small and it is not the reason for this change, but it gives us a bit more room under the 80 MiB size check.

## Decision

- We will remove the embedded cri-dockerd in v1.39, together with `pkg/agent/cridockerd` and the `Executor.Docker` method.
- We will remove `--docker`. The flag is only kept hidden so we can give a clear error: setting it (on the CLI or with `docker: true` in the config file) fails with a fatal error telling the user to install cri-dockerd and use `--container-runtime-endpoint`.
- We will drop the `replace` directives for `docker/docker` and `go-connections`. `docker/docker` will resolve to `v28.5.2` like the rest of the graph, and `go-connections` leaves the graph.
- We will remove the `no_cri_dockerd` build tag, the cri-dockerd version ldflags and `VERSION_CRI_DOCKERD` from the build scripts, and `k3s-io/cri-dockerd` is no longer part of the Kubernetes upgrade process.

### Why a fatal error

We skip the "hidden but working" step from the flag deprecation ADR. Keeping the flag working means keeping cri-dockerd embedded for another minor, with the fork and the Docker pins, which is the work we want to stop.

We fail instead of ignoring the flag, because ignoring it would silently move the node to the embedded containerd: pods get recreated on another runtime and images that only existed in Docker are gone. Deleting the flag right away is not better either: on the CLI it fails with a generic `flag provided but not defined` error, and in the config file it is skipped with a generic warning, which is the same silent switch.

Users can still run Docker with an external cri-dockerd and `--container-runtime-endpoint`, which already works today.

## Consequences

Good:
- No more cri-dockerd fork to maintain, and no more tagging and releasing it when a Kubernetes minor changes the CRI side.
- Docker module is no longer pinned to v25, which means less scanner findings and less dependency conflicts.
- One less CRI startup path, build tag and e2e scenario.
- Release artifact is around 0.44 MiB smaller.

Bad:
- Users running with `--docker` need to install and manage cri-dockerd themselves and point K3s to it with `--container-runtime-endpoint` (e.g. `unix:///run/cri-dockerd.sock`). Things K3s used to pass to the embedded copy, like the CNI network plugin, pause image, CNI bin/conf dirs and streaming address, have to be configured on cri-dockerd directly.
- K3s won't ask Docker for its cgroup driver anymore. The kubelet uses the driver reported by the runtime over CRI when supported, otherwise it falls back to `cgroupfs`, so a Docker daemon using the systemd driver needs `--kubelet-arg=cgroup-driver=systemd`.
- Nodes using `--docker` will fail to start after upgrading to v1.39 until the config is changed. The error is clear, but it is still a breaking change for them, and automated upgrades will leave those nodes down.
- Like any external CRI, the embedded registry mirror can't be used with cri-dockerd.
