# Vela

A fast, beautiful, native, cross-platform client for YouTrack.

## Development

Enter the development environment:

```sh
nix develop -c $SHELL
```

Or use direnv to load it automatically when entering the repository.

Useful commands (aliases are available inside the development shell):

| Full command | Alias | Purpose |
| --- | --- | --- |
| `nix fmt` | `f` | Format and lint source files |
| `nix flake check` | `c` | Run native-system checks, including the macOS app on Darwin |
| `nix flake check --all-systems --no-build` | `ca` | Evaluate all supported systems without building |

Launch the pinned Android API 36 emulator:

```sh
nix run .#android-emulator
```

## Work tracking

[YouTrack's Vela project](https://infrastructure.youtrack.cloud/issues?q=project:%20vela) owns work items, requirements, decisions, and completion state. GitHub owns source changes, pull-request review, CI, and merge history. GitHub Issues are disabled.

Each pull request links to its work item with a title in the form `vela-123: Task summary` and a body containing only the corresponding YouTrack issue URL. Opening a PR links or creates its work item automatically; existing review descriptions are retained in YouTrack. Draft reviews are In Progress, and ready reviews are in Review. Changing a PR's draft state updates the task only when the PR is the task's source review and the current status permits the transition. HOLD is never overridden.

General PR discussions and review decisions appear in YouTrack with a link to their GitHub source. Inline review threads remain on GitHub, with a linked summary in YouTrack. Add `complete-issue-on-merge` only when merging that PR should close its YouTrack work item. For incremental PRs that leave work unfinished, omit the label.
