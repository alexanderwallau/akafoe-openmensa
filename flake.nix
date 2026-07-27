{
  description = "An OpenMensa-compatible webserver for AKAFOE";

  inputs.nixpkgs.url = "nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-linux" "x86_64-darwin" "aarch64-linux" "aarch64-darwin" ];
      forAllSystems = nixpkgs.lib.genAttrs systems;
    in {
      packages = forAllSystems (system:
        let pkgs = import nixpkgs { inherit system; };
        in {
          akafoe-openmensa = pkgs.buildGoModule {
            pname = "akafoe-openmensa";
            version = builtins.substring 0 8 (self.lastModifiedDate or "19700101");
            src = ./.;
            vendorHash = null;
          };
          default = self.packages.${system}.akafoe-openmensa;
        });
      nixosModules.default = import ./nix/module.nix;
    };
}
