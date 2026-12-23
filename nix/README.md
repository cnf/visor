# Nix

| Output | What |
|---|---|
| `packages.<system>.{visor,default}` | `visord`, `visor-overlay`, `visor-toggle`, the QML in `share/visor/ui/`, user units in `lib/systemd/user/` |
| `overlays.default` | adds `pkgs.visor` |
| `homeManagerModules.default` (alias `homeModules.default`) | `services.visor`: daemon + overlay as user services |
| `formatter.<system>` | `nixfmt` |

## Add the input

```nix
inputs.visor = {
  url = "github:<you>/visor";        # or "path:/home/you/Documents/Projects/visor"
  inputs.nixpkgs.follows = "nixpkgs";
};
```

`follows` builds visor against your own channel. That works as long as the
channel's Go is at least the `go` line in `go.mod`, and it has `quickshell`.

## Try it

```sh
nix run .#            # visord in the foreground
nix run .#visor -- -once
nix build .#          # result/bin/{visord,visor-overlay,visor-toggle}
```

## home-manager

```nix
{ inputs, ... }: {
  imports = [ inputs.visor.homeManagerModules.default ];

  services.visor = {
    enable = true;
    quotaUrl = "http://localhost:8080/admin/quota";   # optional; omit to hide the quota row
  };
}
```

Then bind `visor-toggle` to a key in your Hyprland config.

Both units hang off `graphical-session.target`, so they start with the
Hyprland session and stop with it. `visor-overlay` starts hidden and
`visor-toggle` shows or hides it. `visor-toggle` is on `PATH` through `home.packages`.

| Option | Default | Maps to |
|---|---|---|
| `enable` | `false` | |
| `package` | this flake's build | |
| `quotaUrl` | `null` | `-quota-url` (must be `http(s)://host/path`) |
| `interval` | `"1s"` | `-interval` |
| `slowInterval` | `"10s"` | `-slow-interval` |
| `extraArgs` | `[ ]` | appended to `visord` |
| `overlay.enable` | `true` | runs `visor-overlay` as a user service |

Set `overlay.enable = false` if you start the overlay yourself, for example
with `exec-once = visor-overlay` in Hyprland.

Hyprland blur and animation for the panel are layer rules on namespace
`visor`. See the top-level README.

## Without home-manager

```sh
nix build .# && systemctl --user link ./result/lib/systemd/user/visord.service ./result/lib/systemd/user/visor-overlay.service
systemctl --user enable --now visord visor-overlay
```

`visord.service` reads optional environment from `~/.config/visor/env`
(e.g. `VISOR_QUOTA_URL=...`).

## vendorHash

visor uses only the Go standard library, so `vendorHash = null` and there
is no `go.sum`. If you add a dependency, set `vendorHash = lib.fakeHash` in
`nix/package.nix`, build once, and paste the `got:` hash.
