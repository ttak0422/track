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
            # The Go and browser search tests must read the same fixture.
            ./web/src/staticSearch.cases.json
            # Check the SVG palette against the light side of the reader's theme tokens.
            ./web/src/styles.css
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
            # Use the lockfile's integrity hashes, but keep the original package.json.
            # Rewriting direct dependencies to file: URLs breaks npm's version matching
            # for the KaTeX overrides on mermaid and rehype-katex (EOVERRIDE).
            npmDeps = (pkgs.importNpmLock { npmRoot = ./web; }).overrideAttrs {
              package = builtins.readFile ./web/package.json;
            };
            npmConfigHook = pkgs.importNpmLock.npmConfigHook;
            installPhase = ''
              runHook preInstall
              cp -r dist $out
              runHook postInstall
            '';
          };

          track-cli = pkgs.buildGoModule {
            pname = "track";
            version = "0.1.0";
            src = fileset.toSource {
              root = ./.;
              fileset = goFiles;
            };
            vendorHash = "sha256-np4CpJF7ZHMFDYzm53URmzpTbrMZlbDEUy/rFQjFnA0=";
            ldflags = [ "-X github.com/ttak0422/track/internal/cli.readerFrontend=${web-dist}" ];
            subPackages = [
              "cmd/track"
              "cmd/track-lsp"
              "cmd/track-goda"
            ];
          };

          goda-vim = pkgs.vimUtils.buildVimPlugin {
            pname = "goda.vim";
            version = "0.23.0";
            src = pkgs.fetchFromGitHub {
              owner = "Shougo";
              repo = "goda.vim";
              rev = "2622e97b0f88dc4cf559baafbcea9e6efb4994cc";
              hash = "sha256-lmJP6NPICFh6kHuFswzcfk4SNt0ZAUWlPsmuv9M7TS8=";
            };
          };
          track = pkgs.vimUtils.buildVimPlugin {
            pname = "track";
            version = "0.1.0";
            dependencies = [ goda-vim ];
            src = fileset.toSource {
              root = ./.;
              fileset = fileset.unions [
                ./lua
                ./doc
              ];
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
            inherit track track-cli;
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
