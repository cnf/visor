{ pkgs, ... }: {
  env.VISOR_QUOTA_URL="http://arbiter.localhost/admin/quota";
  languages.go.enable = true;
  packages = [ pkgs.golangci-lint pkgs.quickshell pkgs.kdePackages.qtdeclarative ];
  processes = {
    visord.exec = "go run ./cmd/visord/main.go";
    qs.exec = "qs -p ./ui/shell.qml";
  };
}
