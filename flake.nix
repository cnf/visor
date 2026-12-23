{
  description = "visor: Hyprland overlay that says what's wrong with the machine";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      lib = nixpkgs.lib;
      systems = [
        "x86_64-linux"
        "aarch64-linux"
      ];
      forAll = f: lib.genAttrs systems (s: f nixpkgs.legacyPackages.${s});

      shortRev = self.shortRev or self.dirtyShortRev or "unknown";
      date = self.lastModifiedDate or null;
      version = "git-${shortRev}" + lib.optionalString (date != null) "-${builtins.substring 0 8 date}";
    in
    {
      packages = forAll (pkgs: rec {
        visor = pkgs.callPackage ./nix/package.nix { inherit version; };
        default = visor;
      });

      overlays.default = final: _prev: {
        visor = final.callPackage ./nix/package.nix { inherit version; };
      };

      homeManagerModules.default = import ./nix/hm-module.nix self;
      homeModules.default = self.homeManagerModules.default;

      formatter = forAll (pkgs: pkgs.nixfmt);
    };
}
