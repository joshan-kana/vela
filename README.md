# Vela

A fast, beautiful, native, cross-platform client for YouTrack.

## Development

Enter the development environment:

```sh
nix develop -c $SHELL
```

Or use direnv to load it automatically when entering the repository.

Useful commands:

```sh
nix fmt          # alias: fmt
nix flake check  # alias: chk
```

Launch the pinned Android API 36 emulator:

```sh
nix run .#android-emulator
```

## Contribution workflow

[Vela's YouTrack project](https://infrastructure.youtrack.cloud/issues?q=project:%20vela) tracks requirements, priorities, dependencies, and completion. GitHub tracks implementation branches, pull requests, code review, and merge history.

Open a pull request when a change is intended to land. Include an existing `vela-N` issue ID in its title to link the work, or leave the ID out to create a new task automatically. The linking workflow normalizes the PR title to the task summary and its body to the task URL, preserving the original PR description in YouTrack.

Draft pull requests start new tasks **In Progress**; ready pull requests start them in **Review**. Switching the source PR between draft and ready updates those two states when appropriate, without overriding **HOLD** or changing a shared task because a secondary PR changed.

General PR discussions and submitted review decisions are reflected in the linked YouTrack task with links to their GitHub originals. Inline review threads remain on GitHub alongside the relevant diff.

Use the `complete-issue-on-merge` label only when merging the PR completes the task. Without the label, merging leaves the task open for additional implementation or validation.
