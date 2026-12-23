self:
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.services.visor;
in
{
  options.services.visor = {
    enable = lib.mkEnableOption "visor, the system-state daemon and its overlay";

    package = lib.mkOption {
      type = lib.types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "visor.packages.\${system}.default";
      description = "The visor package.";
    };

    quotaUrl = lib.mkOption {
      type = lib.types.nullOr (lib.types.strMatching "https?://[^[:space:]/]+/[^[:space:]]*");
      default = null;
      example = "http://localhost:8080/admin/quota";
      description = "LLM quota endpoint (`-quota-url`). null hides the quota row.";
    };

    interval = lib.mkOption {
      type = lib.types.str;
      default = "1s";
      description = "Sample interval for cpu/gpu/power (`-interval`, Go duration).";
    };

    slowInterval = lib.mkOption {
      type = lib.types.str;
      default = "10s";
      description = "Network/tailscale/quota check interval (`-slow-interval`, Go duration).";
    };

    extraArgs = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ ];
      description = "Extra arguments for visord.";
    };

    overlay.enable = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = ''
        Run the quickshell overlay as a user service. It starts hidden;
        bind `visor-toggle` to a key to show it.
      '';
    };
  };

  config = lib.mkIf cfg.enable {
    home.packages = [ cfg.package ]; # visor-toggle for the key binding

    systemd.user.services.visord = {
      Unit = {
        Description = "visor system-state daemon";
        PartOf = [ "graphical-session.target" ];
        After = [ "graphical-session.target" ];
      };
      Service = {
        ExecStart = lib.escapeShellArgs (
          [
            (lib.getExe cfg.package)
            "-interval"
            cfg.interval
            "-slow-interval"
            cfg.slowInterval
          ]
          ++ lib.optionals (cfg.quotaUrl != null) [
            "-quota-url"
            cfg.quotaUrl
          ]
          ++ cfg.extraArgs
        );
        Restart = "on-failure";
        RestartSec = 2;
      };
      Install.WantedBy = [ "graphical-session.target" ];
    };

    systemd.user.services.visor-overlay = lib.mkIf cfg.overlay.enable {
      Unit = {
        Description = "visor overlay (quickshell)";
        PartOf = [ "graphical-session.target" ];
        After = [
          "graphical-session.target"
          "visord.service"
        ];
        Wants = [ "visord.service" ];
      };
      Service = {
        ExecStart = "${cfg.package}/bin/visor-overlay";
        Restart = "on-failure";
        RestartSec = 2;
      };
      Install.WantedBy = [ "graphical-session.target" ];
    };
  };
}
