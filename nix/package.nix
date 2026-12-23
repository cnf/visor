{
  lib,
  buildGoModule,
  makeWrapper,
  quickshell,
  version ? "dev",
}:
buildGoModule {
  pname = "visor";
  inherit version;

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../cmd
      ../internal
      (lib.fileset.fileFilter (f: f.hasExt "qml") ../ui)
    ];
  };

  # stdlib only: no go.sum, nothing to vendor
  vendorHash = null;
  subPackages = [ "cmd/visord" ];
  env.CGO_ENABLED = 0;
  ldflags = [
    "-s"
    "-w"
  ];

  nativeBuildInputs = [ makeWrapper ];

  # The overlay is QML run by quickshell. visor-overlay starts it and
  # visor-toggle shows/hides it (bind that to a key in Hyprland).
  postInstall = ''
    mkdir -p $out/share/visor/ui
    cp ui/*.qml $out/share/visor/ui/

    makeWrapper ${lib.getExe quickshell} $out/bin/visor-overlay \
      --add-flags "-p $out/share/visor/ui/shell.qml"
    makeWrapper ${lib.getExe quickshell} $out/bin/visor-toggle \
      --add-flags "-p $out/share/visor/ui/shell.qml ipc call visor toggle"

    # Plain user units for machines without the home-manager module:
    #   systemctl --user link $out/lib/systemd/user/visor{d,-overlay}.service
    mkdir -p $out/lib/systemd/user
    cat > $out/lib/systemd/user/visord.service <<EOF
    [Unit]
    Description=visor system-state daemon
    PartOf=graphical-session.target
    After=graphical-session.target

    [Service]
    ExecStart=$out/bin/visord
    EnvironmentFile=-%E/visor/env
    Restart=on-failure
    RestartSec=2

    [Install]
    WantedBy=graphical-session.target
    EOF
    cat > $out/lib/systemd/user/visor-overlay.service <<EOF
    [Unit]
    Description=visor overlay (quickshell)
    PartOf=graphical-session.target
    After=graphical-session.target visord.service
    Wants=visord.service

    [Service]
    ExecStart=$out/bin/visor-overlay
    Restart=on-failure
    RestartSec=2

    [Install]
    WantedBy=graphical-session.target
    EOF
  '';

  meta = {
    description = "Hyprland overlay that says what's wrong with the machine";
    platforms = lib.platforms.linux;
    mainProgram = "visord";
  };
}
