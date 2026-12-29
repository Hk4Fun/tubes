{
  description = "tubes — SSH tunnel manager with a macOS systray menu";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs =
    { self, nixpkgs }:
    let
      systems = [ "aarch64-darwin" "x86_64-darwin" ];
      eachSystem = nixpkgs.lib.genAttrs systems;
      mkPkgs = system: nixpkgs.legacyPackages.${system};
    in
    {
      packages = eachSystem (
        system:
        let
          pkgs = mkPkgs system;
        in
        {
          default = pkgs.buildGoModule {
            pname = "tubes";
            version = self.shortRev or self.dirtyShortRev or "0.0.0";

            # Exclude VCS metadata, the locally-built binary, and scratch notes
            # from the store copy.
            src = pkgs.lib.cleanSourceWith {
              src = self;
              filter =
                path: type:
                let
                  base = baseNameOf path;
                in
                base != ".git" && base != "tubes" && base != "PLAN.md";
            };

            # getlantern/systray uses cgo + Cocoa on macOS; the default
            # CGO_ENABLED=0 build would fail to link.
            env.CGO_ENABLED = "1";

            vendorHash = "sha256-F7XM7UYS9NFHOWMMYJiCDxzcm+WapwTyMFqbtkZKp28=";

            meta = with pkgs.lib; {
              description = "SSH tunnel manager with a macOS systray menu";
              homepage = "https://github.com/guildencrantz/tubes";
              license = licenses.mit;
              mainProgram = "tubes";
              platforms = platforms.darwin;
            };
          };
        }
      );

      devShells = eachSystem (
        system:
        let
          pkgs = mkPkgs system;
        in
        {
          default = pkgs.mkShell {
            packages = [
              pkgs.go
              pkgs.golangci-lint
            ];
          };
        }
      );

      # home-manager module: programs.tubes.{enable,package,settings,
      # environmentVariables} — installs the binary, writes
      # ~/.config/tubes.yaml, and runs tubes as a launchd agent (darwin).
      homeManagerModules.default = import ./nix/home-manager.nix self;
    };
}