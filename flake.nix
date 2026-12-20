{
  description = "track - Markdown vaults for Neovim";

  inputs = {
    nixpkgs.url = "github:nixos/nixpkgs/nixos-unstable";
    flake-parts.url = "github:hercules-ci/flake-parts";
    git-hooks = {
      url = "github:cachix/git-hooks.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    inputs@{ flake-parts, ... }:
    flake-parts.lib.mkFlake { inherit inputs; } {
      systems = [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ];
      perSystem =
        {
          self',
          system,
          pkgs,
          lib,
          ...
        }:
        let
          inherit (lib) fileset;

          goFiles = fileset.unions [
            ./go.mod
            (fileset.maybeMissing ./go.sum)
            (fileset.fileFilter (file: file.hasExt "go") ./.)
            # Builtin templates are embedded (builtin/*.template.md via go:embed), so the non-.go assets
            # must be part of the build source too.
            ./builtin
            # The CLI embeds the very same skills that Home Manager can install.
            ./plugins/track/skills
            # The calendar's stable IANA identifier allowlist is embedded alongside its Go code.
            ./internal/track/calendarevent/zones.txt
            ./internal/track/search/testdata/body.json
            # The Babel integration test exercises the shipped literate source.
            ./examples/literate-dotfiles/dotfiles.md
          ];

          # The React frontend source, excluding generated/installed directories.
          webFiles = fileset.difference ./web (
            fileset.unions [
              (fileset.maybeMissing ./web/node_modules)
              (fileset.maybeMissing ./web/dist)
            ]
          );

          # track web serves the same read-only build used for static publishing.
          web-dist = pkgs.buildNpmPackage {
            pname = "track-web";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./web;
              fileset = webFiles;
            };
            npmDepsHash = "sha256-JEcNu8uGRdzgEnQGzgai0DXe5MzRmBd9b6aO4mpr5vI=";
            installPhase = ''
              runHook preInstall
              cp -r dist $out
              runHook postInstall
            '';
          };

          goVendorHash = "sha256-yB4khcvyV2XNJON2IDEOp5b1wpBtw7XbxnlbE366dkY=";

          track-cli = pkgs.buildGoModule {
            pname = "track";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            ldflags = [ "-X github.com/ttak0422/track/internal/cli.readerFrontend=${web-dist}" ];
            subPackages = [
              "cmd/track"
              "cmd/track-lsp"
              "cmd/track-goda"
            ];
          };

          # Fetch tools are separate binaries in the same module (docs/spec/fetch.md): each converts
          # one external source into Canonical JSONL, packaged on its own so installing track never
          # pulls in fetchers (and vice versa).
          track-fetch-rss = pkgs.buildGoModule {
            pname = "track-fetch-rss";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            subPackages = [ "cmd/track-fetch-rss" ];
          };

          track-fetch-web = pkgs.buildGoModule {
            pname = "track-fetch-web";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            subPackages = [ "cmd/track-fetch-web" ];
          };

          track-fetch-elem = pkgs.buildGoModule {
            pname = "track-fetch-elem";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            subPackages = [ "cmd/track-fetch-elem" ];
          };

          track-fetch-jquants = pkgs.buildGoModule {
            pname = "track-fetch-jquants";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            subPackages = [ "cmd/track-fetch-jquants" ];
          };

          track-fetch-kindle = pkgs.buildGoModule {
            pname = "track-fetch-kindle";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = goVendorHash;
            subPackages = [ "cmd/track-fetch-kindle" ];
          };

          goda-vim = pkgs.vimUtils.buildVimPlugin {
            pname = "goda.vim";
            version = "0.12.0";
            src = pkgs.fetchFromGitHub {
              owner = "Shougo";
              repo = "goda.vim";
              rev = "dbaf180e128608146ab0e4176860b5f7ed15a90e";
              hash = "sha256-O/DGGOWdCVQSFoZ2KH0WYALdYpQ3AUvuwv+UoRkx4Zw=";
            };
          };
          track = pkgs.vimUtils.buildVimPlugin {
            pname = "track";
            version = "0.1.0";
            dependencies = [ goda-vim ];
            src = fileset.toSource {
              root = ./.;
              fileset = ./lua;
            };
            postPatch = ''
              substituteInPlace lua/track/client.lua \
                --replace-fail \
                  'local bundled_binary_path = nil' \
                  'local bundled_binary_path = "${track-cli}/bin/track"'
              substituteInPlace lua/track/goda.lua \
                --replace-fail \
                  'local bundled_binary_path = nil' \
                  'local bundled_binary_path = "${track-cli}/bin/track-goda"'
              substituteInPlace lua/track/lsp.lua \
                --replace-fail \
                  'local bundled_lsp_binary_path = nil' \
                  'local bundled_lsp_binary_path = "${track-cli}/bin/track-lsp"'
            '';
          };
        in
        {
          checks = {
            skills = pkgs.runCommand "track-skills-check" { nativeBuildInputs = [ pkgs.python3 ]; } ''
              python3 ${./scripts/check-skills.py} ${track-cli}/bin/track --root ${inputs.self} \
                --package ${self'.packages.track-skills}/share/agent-skills
              touch "$out"
            '';
            pre-commit-check = inputs.git-hooks.lib.${system}.run {
              src = ./.;
              hooks = {
                deadnix.enable = true;
                nixfmt.enable = true;
                statix.enable = true;
                gofmt.enable = true;
              };
            };
          };

          apps = import ./nix/apps {
            inherit self' pkgs;
          };

          packages = {
            default = track;
            track-skills = pkgs.runCommand "track-skills" { } ''
              mkdir -p "$out/share"
              cp -R ${./plugins/track/skills} "$out/share/agent-skills"
            '';
            inherit
              track
              track-cli
              track-fetch-rss
              track-fetch-web
              track-fetch-elem
              track-fetch-jquants
              track-fetch-kindle
              ;
          };

          devShells.default = pkgs.mkShell {
            inherit (self'.checks.pre-commit-check) shellHook;
            packages = [
              pkgs.go
              pkgs.nodejs_22
              pkgs.python3
            ];
          };
        };
    };
}
