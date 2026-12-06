{
  description = "mixtui - Terminal UI for Apple Music and YouTube";

  inputs.nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";

  outputs = { self, nixpkgs }:
    let
      systems = [ "x86_64-darwin" "aarch64-darwin" ];
      eachSystem = f: nixpkgs.lib.genAttrs systems (system:
        f (import nixpkgs { inherit system; }));
    in {
      packages = eachSystem (pkgs: rec {
        default = mixtui;
        mixtui = pkgs.buildGoModule {
          pname = "mixtui";
          version = "unstable";
          src = ./.;
          vendorHash = "sha256-SMhllO87YlmySHroKfPq1pHb67CwHaZ3XMp3t983etc=";
          postInstall = ''
            mkdir -p $out/share/mixtui
            cp -r assets $out/share/mixtui/
          '';
          meta = with pkgs.lib; {
            description = "Terminal UI for Apple Music (macOS)";
            mainProgram = "mixtui";
            platforms = platforms.darwin;
            homepage = "https://github.com/sebasreateguib/mixtui";
          };
        };
      });
    };
}
