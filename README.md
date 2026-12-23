# visor

A keyboard-toggled overlay for Hyprland that says what's wrong with the machine.
It doesn't just list numbers: CPU/GPU hogs, throttling, memory pressure, battery
drain, network (with captive-portal and DNS diagnosis) and Tailscale, with actions.

```
visord (Go daemon)  ──NDJSON state, 1/s──▶  ui/shell.qml (Quickshell layer-shell overlay)
                    ◀──{"action","arg"}────
          $XDG_RUNTIME_DIR/visor.sock
```

The daemon does all collection and diagnosis. The UI only renders, so it can be
replaced without touching the collectors.

## Run
```sh
devenv shell
go build -o visord ./cmd/visord
./visord -once          # one pretty snapshot, sanity check
./visord &              # serve
qs -p ./ui/shell.qml    # overlay (starts hidden)
qs -p ./ui/shell.qml ipc call visor toggle
```
or `devenv up` to run both.

Hyprland:
```
exec-once = qs -p /path/to/visor/ui/shell.qml
bind = SUPER, F12, exec, qs -p /path/to/visor/ui/shell.qml ipc call visor toggle
```
`contrib/visord.service` is a systemd user unit for the daemon.

Tailscale up/down/exit-node needs a one-time `sudo tailscale set --operator=$USER`.

LLM quota is off by default. Point visord at the router's endpoint with
`-quota-url http://<router>/admin/quota` or `VISOR_QUOTA_URL`. It is fetched at
most every 30 s; if a fetch fails, the last numbers stay up and are marked stale.

## Layout
| Path | What |
|---|---|
| `cmd/visord` | daemon: fast loop (1 s: cpu/gpu/power), slow loop (10 s or on demand: net, tailscale) |
| `internal/state` | the JSON contract between daemon and UI |
| `internal/collect` | procfs/sysfs/network/tailscale readers |
| `internal/diagnose` | rules → findings; thresholds are first guesses, tune them here |
| `internal/server` | unix socket broadcast + action requests |
| `ui/shell.qml` | Quickshell host: layer-shell window, socket, IPC toggle |
| `ui/Panel.qml` | the panel itself, a pure view over one state object (plus `Theme`, `Glass`, `Pipeline`, `Label`) |
| `ui/preview/` | headless renderer: `render.sh out.png a.json …` draws Panel.qml from state files |

## Protocol
Server → client, one JSON object per line:
- `{"type":"state", ...}`: see `internal/state/state.go`. Sent on connect (latest) and every interval.
- `{"type":"result","action","arg","ok","output"}`: reply to an action.

Client → server: `{"action":"<name>","arg":"<string>"}`. Actions form a fixed whitelist
(`refresh`, `ts-up`, `ts-down`, `ts-exit-node`, `ts-ping`, `ts-netcheck`). Each maps to a fixed
argv, and nothing goes through a shell.

## Gates
```sh
devenv shell -- bash -c 'go vet ./... && go test -race -count=1 ./... && golangci-lint run'
```

## Known limits
- Latency is TCP-connect RTT; unprivileged ICMP is off on hydra (`ping_group_range = 0 0`).
- Per-process GPU only sees your own user's processes (fdinfo needs ptrace access).
- AMD only for GPU (amdgpu sysfs + DRM fdinfo); CPU temperature reads `k10temp`.
