# Vela

A fast, beautiful, native, cross-platform client for YouTrack.

## Development

Enter the development environment:

```sh
nix develop -c $SHELL
```

Or use direnv to load it automatically when entering the repository.

Common commands:

```sh
nix fmt | f                                    # format and lint source files
nix flake check | c                            # run native-system validation
nix flake check --all-systems --no-build | ca  # evaluate all supported systems
```

Launch the pinned Android API 36 emulator:

```sh
nix run .#android-emulator
```
