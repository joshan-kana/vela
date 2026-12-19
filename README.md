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

## macOS planning

Open **Planning** from My Work to switch between Timeline, Calendar, and Agenda.
Vela derives spans and deadlines from each project's YouTrack date fields;
issues without dates remain in the unscheduled section. Timeline bars can be
moved or resized by whole calendar days. The native Agenda supports `j`/`k`
navigation and `u`/`d` half-page jumps.

**Show calendars** optionally displays read-only system calendar events as
occupied time. Calendars named Tasks or YouTrack are excluded to avoid showing
mirrored issues twice. Vela does not create or modify calendar events.
