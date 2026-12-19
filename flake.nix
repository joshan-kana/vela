{
  description = "Vela: a fast, native frontend for YouTrack";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixpkgs-unstable";
    flake-utils.url = "github:numtide/flake-utils";

    rust-overlay = {
      url = "github:oxalica/rust-overlay";
      inputs.nixpkgs.follows = "nixpkgs";
    };

    treefmt-nix = {
      url = "github:numtide/treefmt-nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };

    pre-commit-hooks = {
      url = "github:cachix/git-hooks.nix";
      inputs.nixpkgs.follows = "nixpkgs";
    };
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
      rust-overlay,
      treefmt-nix,
      pre-commit-hooks,
      ...
    }:
    (flake-utils.lib.eachSystem
      [
        "x86_64-linux"
        "aarch64-linux"
        "aarch64-darwin"
      ]
      (
        system:
        let
          pkgs = import nixpkgs {
            inherit system;
            overlays = [ (import rust-overlay) ];
            config = {
              allowUnfree = true;
              android_sdk.accept_license = true;
            };
          };

          androidComposition = pkgs.androidenv.composeAndroidPackages {
            platformVersions = [ "36" ];
            buildToolsVersions = [ "36.0.0" ];
            includeNDK = true;
            ndkVersions = [ "27.1.12297006" ];
            includeCmake = true;
            cmakeVersions = [ "3.22.1" ];
            includeEmulator = false;
            includeSystemImages = false;
          };

          androidSdk = androidComposition.androidsdk;
          androidSdkRoot = "${androidSdk}/libexec/android-sdk";
          androidNdkRoot = "${androidSdkRoot}/ndk/27.1.12297006";

          emulatorAbi = if pkgs.stdenv.hostPlatform.isAarch64 then "arm64-v8a" else "x86_64";

          rustToolchain = pkgs.rust-bin.stable.latest.default.override {
            extensions = [
              "clippy"
              "rust-src"
              "rustfmt"
            ];
            targets = [
              "aarch64-linux-android"
              "armv7-linux-androideabi"
              "i686-linux-android"
              "x86_64-linux-android"
            ]
            ++ pkgs.lib.optionals pkgs.stdenv.hostPlatform.isDarwin [
              "aarch64-apple-darwin"
              "aarch64-apple-ios"
            ]
            ++ pkgs.lib.optionals (pkgs.stdenv.hostPlatform.isDarwin && pkgs.stdenv.hostPlatform.isAarch64) [
              "aarch64-apple-ios-sim"
            ]
            ++ pkgs.lib.optionals (pkgs.stdenv.hostPlatform.isDarwin && pkgs.stdenv.hostPlatform.isx86_64) [
              "x86_64-apple-ios"
            ];
          };

          rustPlatform = pkgs.makeRustPlatform {
            cargo = rustToolchain;
            rustc = rustToolchain;
          };

          nativeAppCheck = pkgs.buildNpmPackage {
            pname = "vela-native-check";
            version = "0";

            src = ./apps/native;
            npmDepsHash = "sha256-+AQNKeRv5c++DtG4KyJ+jkfWmsmOXioolV+P4tSpkY8=";

            dontNpmBuild = true;

            buildPhase = ''
              runHook preBuild
              npm run lint
              npm run typecheck
              npm test -- --runInBand
              runHook postBuild
            '';

            installPhase = ''
              touch "$out"
            '';
          };

          macosAppCheck = rustPlatform.buildRustPackage {
            pname = "vela-macos-app-check";
            version = "0";

            src = self;
            cargoLock.lockFile = ./Cargo.lock;

            buildPhase = ''
              runHook preBuild
              export PATH="$PATH:/usr/bin"
              export ARCHS=arm64
              ./scripts/build-rust-macos.sh Debug
              export DEVELOPER_DIR="$(env -u DEVELOPER_DIR /usr/bin/xcode-select -p)"
              export SDKROOT="$(env -u SDKROOT /usr/bin/xcrun --sdk macosx --show-sdk-path)"
              export VELA_RUST_ARCHIVE_PATH="$PWD/target/vela-macos/debug/libvela_ffi.a"
              export VELA_CODESIGN_IDENTITY="-"
              app_path="$(./scripts/build-macos-app.sh Debug)"
              plutil -lint apps/macos/Info.plist
              codesign --verify --deep --strict "$app_path"
              mkdir -p "$out"
              cp -R "$app_path" "$out/Vela.app"
              runHook postBuild
            '';

            installPhase = "true";
            doCheck = false;
          };

          rustWorkspaceCheck = rustPlatform.buildRustPackage {
            pname = "vela-workspace-check";
            version = "0";

            src = self;

            cargoLock.lockFile = ./Cargo.lock;

            nativeBuildInputs = with pkgs; [
              cmake
              pkg-config
            ];

            buildPhase = ''
              runHook preBuild
              cargo clippy --workspace --all-targets --all-features -- -D warnings
              runHook postBuild
            '';

            checkPhase = ''
              runHook preCheck
              cargo test --workspace --all-features
              runHook postCheck
            '';

            installPhase = ''
              touch "$out"
            '';
          };

          markdownOptions = [
            "--disable"
            "MD013"
            "--extend-enable"
            "MD060"
            "--config"
            ''MD060.style = "aligned"''
          ];

          treefmt = treefmt-nix.lib.evalModule pkgs {
            projectRootFile = "flake.nix";

            programs = {
              clang-format.enable = true;
              gofmt.enable = true;
              deadnix.enable = true;
              yamllint = {
                enable = true;
                settings = {
                  extends = "default";
                  rules = {
                    comments.min-spaces-from-content = 1;
                    document-start = "disable";
                    line-length = "disable";
                    truthy.check-keys = false;
                  };
                };
              };
              ktlint.enable = true;
              nixfmt.enable = true;
              prettier.enable = true;
              rumdl-check.enable = true;
              rumdl-format.enable = true;
              rustfmt.enable = true;
              shellcheck.enable = true;
              shfmt = {
                enable = true;
                useEditorConfig = true;
              };
              statix.enable = true;
              taplo.enable = true;
              typos.enable = true;
              xmllint.enable = true;
            };

            settings.formatter = {
              clang-format.includes = pkgs.lib.mkForce [
                "*.c"
                "*.cc"
                "*.cpp"
                "*.h"
                "*.hh"
                "*.hpp"
                "*.m"
                "*.mm"
              ];

              groovy-lint = {
                command = pkgs.lib.getExe pkgs.npm-groovy-lint;
                includes = [ "*.gradle" ];
                options = [
                  "--noserver"
                  "--format"
                  "--failon"
                  "warning"
                ];
              };

              xmllint.includes = pkgs.lib.mkForce [ "*.xml" ];

              prettier.excludes = [ "*.md" ];

              actionlint = {
                command = pkgs.lib.getExe pkgs.actionlint;
                includes = [
                  ".github/workflows/*.yml"
                  ".github/workflows/*.yaml"
                ];
                priority = 2;
              };

              statix.priority = 1;
              deadnix.priority = 2;
              nixfmt.priority = 3;

              rumdl-format = {
                options = markdownOptions;
                priority = 1;
              };

              rumdl-check = {
                options = pkgs.lib.mkForce (
                  [
                    "check"
                    "--fix"
                  ]
                  ++ markdownOptions
                );
                priority = 2;
              };

              yamllint.options = pkgs.lib.mkAfter [ "--strict" ];

              toml-lint = {
                command = pkgs.lib.getExe pkgs.taplo;
                options = [ "lint" ];
                includes = [ "*.toml" ];
              };

              cppcheck = {
                command = pkgs.lib.getExe' pkgs.cppcheck "cppcheck";
                includes = [
                  "*.c"
                  "*.cc"
                  "*.cpp"
                  "*.h"
                  "*.hh"
                  "*.hpp"
                ];
                options = [
                  "--enable=warning,style,performance,portability"
                  "--check-level=exhaustive"
                  "--inconclusive"
                  "--error-exitcode=1"
                  "--quiet"
                ];
              };

              editorconfig-check = {
                command = pkgs.lib.getExe pkgs.editorconfig-checker;
                options = [ "-disable-indent-size" ];
                includes = [ "*" ];
                # gofmt validates Go syntax, including indentation inside raw literals.
                excludes = [
                  "*.bat"
                  "*.go"
                  "*.jar"
                  "*.keystore"
                  "*.png"
                ];
              };

              typos = {
                includes = pkgs.lib.mkForce [ "*.md" ];
                options = pkgs.lib.mkForce [ "--force-exclude" ];
                priority = 3;
              };

              swift-format = {
                command = pkgs.lib.getExe pkgs.swift-format;
                includes = [ "*.swift" ];
                options = [
                  "format"
                  "--in-place"
                ];
                priority = 1;
              };

              swift-lint = {
                command = pkgs.lib.getExe pkgs.swift-format;
                includes = [ "*.swift" ];
                options = [
                  "lint"
                  "--strict"
                ];
                priority = 2;
              };

              shfmt.priority = 1;
              shellcheck.priority = 2;
              ktlint.priority = 1;
            };
          };

          preCommit = pre-commit-hooks.lib.${system}.run {
            src = self;

            hooks = {
              repo-quality = {
                enable = true;
                name = "Repository formatting and linting";
                entry = "nix build --no-link .#checks.${system}.repo-quality";
                pass_filenames = false;
              };

              staged-whitespace = {
                enable = true;
                name = "Staged whitespace";
                entry = "${pkgs.lib.getExe pkgs.git} diff --check --cached";
                pass_filenames = false;
                always_run = true;
              };
            };
          };

          formatRepo = pkgs.writeShellScriptBin "f" ''
            exec ${pkgs.lib.getExe treefmt.config.build.wrapper} "$@"
          '';

          checkRepo = pkgs.writeShellScriptBin "c" ''
            exec nix flake check "$@"
          '';

          checkRepoAll = pkgs.writeShellScriptBin "ca" ''
            exec nix flake check --all-systems --no-build "$@"
          '';

          updateDependencies = pkgs.writeShellApplication {
            name = "vela-update";
            runtimeInputs = [
              pkgs.git
              pkgs.nix
              pkgs.nodejs_24
              pkgs.go
              pkgs.nix-update
              pkgs.prefetch-npm-deps
              pkgs.python3
              rustToolchain
            ];
            text = ''
              repo_root="$(git rev-parse --show-toplevel)"
              cd "$repo_root"

              echo "Updating flake inputs..."
              nix flake update

              echo "Updating Cargo dependencies..."
              cargo update

              echo "Updating Go dependencies..."
              (
                cd apps/tui
                go get -u ./...
                go mod tidy
              )

              echo "Refreshing Go vendor hash..."
              nix-update --flake --system "$(nix eval --raw --impure --expr builtins.currentSystem)" --version skip --no-src vela-tui

              echo "Updating npm dependencies..."
              (
                cd apps/native
                npm update --package-lock-only --ignore-scripts
              )

              echo "Refreshing npmDepsHash..."
              npm_hash="$(prefetch-npm-deps apps/native/package-lock.json)"
              python3 - "$npm_hash" <<'PY'
              import re
              import sys
              from pathlib import Path

              npm_hash = sys.argv[1]
              path = Path("flake.nix")
              text = path.read_text()
              text, count = re.subn(
                  r'(?m)^(\s*npmDepsHash = ")[^"]+(";)$',
                  rf'\g<1>{npm_hash}\2',
                  text,
                  count=1,
              )
              if count != 1:
                  raise SystemExit("could not find exactly one npmDepsHash in flake.nix")
              path.write_text(text)
              PY

              echo "Formatting..."
              nix fmt

              echo "Checking..."
              nix flake check
            '';
          };

          tuiPackage = pkgs.buildGoModule rec {
            pname = "vela-tui";
            version = "0.8.7";
            src = ./apps/tui;
            subPackages = [ "." ];
            nativeBuildInputs = pkgs.lib.optionals pkgs.stdenv.hostPlatform.isLinux [ pkgs.makeWrapper ];
            nativeCheckInputs = with pkgs; [
              go-tools
              golangci-lint
            ];
            vendorHash = "sha256-S7CphdGp6yqlVxxjEOPBbum6iA857DxP5Fh0onPJPWE=";
            ldflags = [
              "-s"
              "-w"
              "-X main.version=${version}"
            ];
            preCheck = ''
              go vet ./...
              HOME="$TMPDIR" staticcheck ./...
              HOME="$TMPDIR" golangci-lint run --no-config --enable-only errcheck,bodyclose,nilerr,errorlint,ineffassign,unused ./...
            '';
            checkPhase = ''
              runHook preCheck
              go test ./...
              runHook postCheck
            '';
            postInstall = ''
              mv "$out/bin/tui" "$out/bin/vela-tui"
            '';
            postFixup = pkgs.lib.optionalString pkgs.stdenv.hostPlatform.isLinux ''
              wrapProgram "$out/bin/vela-tui" --prefix PATH : ${
                pkgs.lib.makeBinPath [
                  pkgs.xdg-utils
                  pkgs.wl-clipboard
                  pkgs.xclip
                ]
              }
            '';
            meta = {
              description = "Keyboard-driven YouTrack terminal client";
              homepage = "https://github.com/joshan-kana/vela";
              mainProgram = "vela-tui";
              platforms = pkgs.lib.platforms.unix;
            };
          };

          mkDevShell = if pkgs.stdenv.hostPlatform.isDarwin then pkgs.mkShellNoCC else pkgs.mkShell;
        in
        {
          formatter = treefmt.config.build.wrapper;

          apps.update = {
            type = "app";
            program = "${updateDependencies}/bin/vela-update";
            meta.description = "Update Vela's unpinned dependencies and validate the result";
          };

          packages = {
            vela-tui = tuiPackage;
          }
          // pkgs.lib.optionalAttrs (pkgs.stdenv.hostPlatform.isDarwin || pkgs.stdenv.hostPlatform.isx86_64) {
            android-emulator = pkgs.androidenv.emulateApp {
              name = "vela-android-emulator";
              platformVersion = "36";
              abiVersion = emulatorAbi;
              systemImageType = "google_apis";
              deviceName = "vela-api36-${emulatorAbi}";
              androidUserHome = "$HOME/.cache/vela/android-emulator";
              configOptions = {
                "hw.keyboard" = "yes";
                "hw.gpu.enabled" = "yes";
                "hw.gpu.mode" = "auto";
              };
            };
          };

          devShells.default = mkDevShell {
            packages =
              (with pkgs; [
                androidSdk
                cargo-ndk
                checkRepo
                checkRepoAll
                cmake
                formatRepo
                git
                go
                go-tools
                golangci-lint
                jdk17
                jq
                nixd
                nodejs_24
                pkg-config
                rust-analyzer
                rustToolchain
                swift-format
                treefmt.config.build.wrapper
              ])
              ++ (
                with pkgs;
                lib.optionals stdenv.hostPlatform.isDarwin [
                  cocoapods
                  watchman
                ]
              );

            inherit (preCommit) shellHook;

            ANDROID_HOME = androidSdkRoot;
            ANDROID_SDK_ROOT = androidSdkRoot;
            ANDROID_NDK_HOME = androidNdkRoot;
            ANDROID_NDK_ROOT = androidNdkRoot;
            JAVA_HOME = pkgs.jdk17.home;
            GRADLE_OPTS = "-Dorg.gradle.project.android.aapt2FromMavenOverride=${androidSdkRoot}/build-tools/36.0.0/aapt2";

            RUST_BACKTRACE = "1";
          };

          checks = {
            vela-tui = tuiPackage;
            repo-quality = treefmt.config.build.check self;
            settings-module = import ./nix/settings-module-check.nix { inherit pkgs self; };
            rust-workspace = rustWorkspaceCheck;
          }
          // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isLinux {
            native-app = nativeAppCheck;
          }
          // pkgs.lib.optionalAttrs pkgs.stdenv.hostPlatform.isDarwin {
            macos-app = macosAppCheck;
          };
        }
      )
    )
    // {
      homeManagerModules.default = import ./nix/home-manager.nix { inherit self; };
    };
}
