{ pkgs, ... }: {
  languages.go.enable = true;
  packages = [ pkgs.golangci-lint pkgs.quickshell pkgs.kdePackages.qtdeclarative ];
}
