# Vela

A fast, beautiful, native, cross-platform client for YouTrack.

## Terminal client

A keyboard-first terminal workspace for YouTrack issue management and GitHub review, built
with Go and Bubble Tea. The native Vela applications and the terminal client
share YouTrack as their service but maintain independent local UI state.

### Run

From the Vela repository:

```sh
nix run .#vela-tui
```

To build or test the client directly:

```sh
nix build .#vela-tui
cd apps/tui
go test ./...
go vet ./...
staticcheck ./...
HOME="$TMPDIR" golangci-lint run --no-config --enable-only errcheck,bodyclose,nilerr,errorlint,ineffassign,unused ./...
```

The packaged executable is `vela-tui`.
Open a YouTrack issue directly:

```sh
vela-tui PROJECT-123
vela-tui https://example.youtrack.cloud/issue/PROJECT-123
```

### Navigation

The [Terminal Experience Specification](docs/tui/specification.html) defines
keyboard and pointer navigation, focus ownership, contextual hints, responsive
layouts, and failure/recovery feedback with interactive examples.

| Key                                | Action                                           |
| ---------------------------------- | ------------------------------------------------ |
| `Ctrl+P`                           | Find issues and navigate                         |
| `Ctrl+K`                           | Search actions for the current context           |
| `v`                                | Open saved views                                 |
| `Tab`, `Shift+Tab`                 | Next or previous section, field, or result       |
| `↑`, `↓`, `j`, `k`                 | Navigate non-text lists; in search j/k are typed |
| `Enter`                            | Open the selected item or confirm                |
| `Esc`                              | Go back or dismiss the active dialog             |
| `?` (or `Ctrl+Y` inside an editor) | Contextual help                                  |

From the issue workspace, use `i` to edit project-defined fields, `l` to
create issue relationships, `e` to edit the issue, `c` to compose a comment,
and `p` to navigate to the parent issue when present. Comment Enter inserts a
newline; `Ctrl+S` submits. Leaving the comment composer preserves unfinished
work locally. Leaving an empty new-comment composer clears an older text-only
draft; pending attachments and uncertain submissions remain recoverable.
Pending attachment uploads can be retried with `U`.

Issue quick actions execute configured commands in order and save a private
account-scoped checkpoint before each write. Repeated keys while a quick
action is running do not submit another request. A timeout, interrupted
session, or partially completed action stops without automatically replaying
work. Select the issue and press `u` from Home or an issue list, or `U`
from issue details, to inspect its saved action. Check the actual changes in
YouTrack, then explicitly mark the uncertain step as applied, retry a step
verified not to have applied, or stop the remaining commands locally.
Recovery requires confirmation and resumes only the outstanding steps.
Discarding remaining steps does not undo changes already made in YouTrack.
Recovery identifies the exact saved command, including its field or value.
Press `i` or click **Inspect complete command** to read long and multiline
payloads before deciding. Use arrow keys, PgUp/PgDn, Home/End, or the mouse wheel
to scroll, then Esc to return to recovery choices.

Unfinished drafts and write intents are private to the configured account.
Separate terminals may browse concurrently, but a stale editor cannot overwrite
another terminal's newer draft or acknowledgement. Reopen a changed draft to
inspect its current contents. Quick actions are exclusive while running for the
same account and issue; unconfirmed work entries and attachment uploads cannot
be replaced by a second submission. Clearing a recovery marker requires the
identity of the original operation. Settings saves preserve unrelated changes
made to the configuration file, and conflicting edits are reported instead of
overwritten.

Issue lists select default columns from the fields present in their loaded
issues: status, priority, and assignee appear where available, while project
appears when the list spans multiple projects. A narrow terminal preserves
issue ID and summary. Saved column preferences take precedence over these
contextual defaults.

Issue columns use available State, Priority, and Assignee fields automatically
when possible. Choosing columns in the TUI saves that exact list with
`fields_mode = "manual"`. Existing saved column lists remain manual after an
upgrade, even if they match the former defaults. Set `fields_mode = "auto"` in
the local configuration to restore automatic selection. Home Manager's
`programs.vela-tui.settings.fields` always takes precedence over automatic
selection; omit declarative `fields` when using `fields_mode = "auto"`.

Use `s` in an issue list to sort. The sort dialog follows the configured
navigation keys and works at compact terminal sizes. Select the column and
direction, then press Enter or click Save to persist the choice.

Searchable pickers update as text is entered. The field editor discovers
available choices, requirements, and visibility conditions from the YouTrack
project rather than assuming a fixed workflow. Project schemas refresh after a
short cache lifetime, so server-side field changes become available without
restarting the client.

### Pointer navigation

On the welcome screen, click a connection field to focus it, click Login to
submit, or click a saved server to select it and click again to connect. The
scroll wheel navigates long saved-server lists. Mouse clicks select the visible
record in Home, projects, boards, and issue lists. Click an already selected record again to open it.
Click Home sections or issue sections to switch views. The command
palette, saved-view chooser, global issue search, project picker and project-field
editor also accept pointer selection. A first click selects a row; clicking the
selected row activates it, with the same validation as its keyboard action. The
scroll wheel moves through the currently focused screen or dialog, independent
of remapped navigation keys. Issue quick actions share the same bounded,
scrollable menu across Home, issue lists and issue details; clicking an action
selects it and clicking it again runs it. In issue forms, clicking a visible
field focuses it, and the Save, Back and Help footer controls are clickable.
Clicking an issue property opens its project-defined field editor when editable;
read-only metadata does not act like a control. In issue details, click a
relationship or attachment to select it, then click the selected item again to
open it, just as Enter does. Parent issues and subtasks appear in Relations.
The visible Edit project fields control opens the same inspector as its shortcut.
Clicking the selected project field opens its editor. A calendar day click
selects the date; clicking it again applies it. Calendar controls also accept
pointer input. Scrolling a form moves the hovered content without changing
the focused field. Keyboard shortcuts remain available throughout.

## GitHub code review

GitHub review is optional and uses the user's existing GitHub CLI (`gh`)
authentication. Vela does not store GitHub tokens in its YouTrack preferences or
send them to YouTrack. YouTrack editing remains available when the GitHub CLI is
missing or unauthenticated. Use `gh auth login` beforehand, or press `Ctrl+L` at the
GitHub pull-request prompt (or `L` when browsing a PR) to sign in.

Open the review workspace with `Ctrl+B`, use `g` from a YouTrack issue that
contains GitHub pull request links, or pass a pull request URL or
`owner/repository#number` as an argument. Linked reviews are discovered from
issue descriptions and comments rather than a configured organization.

| Key                         | GitHub review action                                                                  |
| --------------------------- | ------------------------------------------------------------------------------------- |
| `1`–`7`, `Tab`, `Shift+Tab` | Overview, files, commits, review threads, checks, conversation, and pending review    |
| `/`, `Ctrl+R`               | Fuzzy-filter loaded files/commits/threads/checks, or clear the filter                 |
| `Enter`                     | Open the selected file diff, review thread, pending comment, commit, or CI check link |
| `↑↓`, `j/k`, `PgUp/PgDn`    | Move through records and diff lines                                                   |
| `←→`, `h/l`                 | Pan a wide diff horizontally                                                          |
| `[`, `]`                    | Previous or next changed file in the current filter                                   |
| `c` (in a diff)             | Comment on the selected file and original diff line                                   |
| `r`, `R` (in a thread)      | Reply, or resolve/reopen with confirmation                                            |
| `o`, `Enter` (in a thread)  | Open the thread's current diff location; Esc returns to the thread                    |
| `a`, `x`, `s`               | Compose approval, changes request, or general review                                  |
| `m`, `M`, `d`               | Confirmed merge, change merge method, or toggle draft/ready                           |
| `g`, `r`, `?`, `Ctrl+K`     | Open another PR, refresh, contextual help, or command palette                         |

Inline comments are queued locally until the review is submitted. Press
`Ctrl+S` in a composer to save the pending comment or proceed to an explicit
review confirmation. The **Draft** section (`7`) lists queued inline comments, unfinished
line-specific and thread-specific text, and review summaries. `Enter` or
`e` edits the selected entry locally, `z` discards it with confirmation,
and `o` returns to its original source when the location is still valid.
`Z` confirms discarding all queued inline comments without deleting other
unfinished text. Esc preserves local work.

An inline review is tied to the exact PR head, file, side and line. If the head
changes, Vela blocks submission with old coordinates; the Draft section keeps
that text accessible for inspection and removal. Review submissions, thread
changes, draft/ready transitions and merges require current eligibility and
explicit confirmation. Failed or unacknowledged writes are never presented as
successful. Vela never automatically merges a pull request.

Unfinished GitHub replies and inline comments are saved against their original
thread or exact head/file/side/line. Returning to that location resumes its
text without moving it onto another discussion. The Draft section also permits
editing and deliberately discarding these local drafts without a GitHub write.
A lost acknowledgement or interruption during a GitHub write is preserved
across restarts. Vela blocks further writes to that pull request until you
inspect GitHub and explicitly acknowledge the result with `u`. Retrying is
never automatic. At the empty pull-request prompt, `Ctrl+L` opens GitHub
CLI sign-in.

The Checks section includes both GitHub check runs and classic commit statuses.

GitHub is the authority for code changes, reviews, inline threads, checks and
merge state. YouTrack remains the authority for issue scope and status.

### My work

The dashboard uses a saved search named **My Work**, an explicit account-scoped
`my_work_queries` query override, or `for: me #Unresolved` when neither is
configured. Discovery failures are shown as errors rather than interpreted as
an empty saved-search list. The dashboard, command palette, and `m` shortcut
share the same work source.

### Configuration and state

Vela stores user-managed connection and display settings in
`${XDG_CONFIG_HOME:-~/.config}/vela/tui/config.json`. Files containing secrets
are owner-readable, and settings are written atomically. Session state and drafts
live under ${XDG_STATE_HOME:-~/.local/state}/vela/tui/.
Environment credentials (`YOUTRACK_BASE_URL`, `YOUTRACK_TOKEN`) override saved
credentials for the current process without being written to disk. The client
does not load credentials from the current working directory.

#### Declarative preferences with Home Manager

Vela exports `homeManagerModules.default`, which provides
`programs.vela-tui.enable`, `package`, and typed `settings` options. Import the
module in Home Manager, then configure the client:

```nix
{
  imports = [ inputs.vela.homeManagerModules.default ];

  programs.vela-tui = {
    enable = true;
    settings = {
      theme = "terminal";
      page_size = 30;
      keybindings."detail.comment" = [ "x" ];
    };
  };
}
```

The module installs the package and writes only non-secret preferences to
`~/.config/vela/tui/managed.json`. The regular `config.json` remains writable for account credentials and
application-selected preferences; drafts remain under XDG state. Neither is
copied into the Nix store. A declarative setting takes precedence over the entire matching
top-level preference in `config.json`, without replacing the local value on
disk. Remove the declarative setting to restore the local value.

Preferences controlled by Nix cannot be saved from inside the TUI. Attempts to
change them report an error instead of silently drifting from the declaration.
Settings not controlled by Nix remain editable, even when the application uses
`managed.json`. Other than keybindings, changed managed preferences are applied
when Vela is restarted.

Settings and supported quick-action command types are derived from the Go
configuration model, while configurable shortcut names come from the same action
registry used by the TUI. The generated
`apps/tui/config/settings.schema.json` is consumed by the Nix module; Go tests
reject a stale schema. Declarative quick-action commands support `comment`,
`assign`, `update_field`, and `update_board`; board updates accept `values`
without a separate `value`. Invalid action IDs, command types, and shortcut
collisions are rejected before the managed settings are used. Quick-action
shortcuts must be unique, printable single characters within each project;
`f`/`F`, `j`, `k`, `?`, and modal control keys are reserved. Commands require
a nonempty comment body or target field where applicable; assigning nobody,
clearing boards, and clearing a field's value remain supported. Configuration
errors remain visible until the configuration is corrected. To regenerate
after adding or modifying a setting or action:

```sh
cd apps/tui
go run ./cmd/settings-schema > config/settings.schema.json
```

**Keybindings can be edited while the application is running.** Add action
overrides to `config.json` (or use `programs.vela-tui.settings.keybindings`)
without rebuilding or restarting Vela. Printable ASCII characters and named keys
such as `tab` are supported; raw control characters and non-ASCII character
bindings are rejected consistently by Go and Home Manager:

```json
{
  "keybindings": {
    "global.help": ["ctrl+y"],
    "dashboard.projects": ["z"],
    "detail.comment": ["x"]
  }
}
```

Keep existing connection fields and other settings when editing `config.json`.
Only supplied actions are overridden relative to the built-in defaults; if Nix
manages `keybindings`, its action map takes precedence over the whole local
`keybindings` map. Both files are watched for binding changes. Old bindings are released, and contextual
help, footer hints and action-palette hints follow the active keys.
Work-type and relationship search pickers also expose independently configurable
navigation actions; printable characters remain reserved for search input. Invalid or
conflicting bindings are rejected without replacing the last working mapping.
Help shows available actions and all current bindings. Press / inside Help to
filter by shortcut or action. Escape leaves filtering before closing Help.
Inside a focused editor or searchable dialog, `Ctrl+Y` opens Help without
consuming ordinary typed `?` characters. Both bindings are individually
configurable; replacing the Help action replaces both defaults. Text entry
and modal dialogs retain keyboard focus.

Unfinished issue/comment drafts and session locations are private files under
the user's XDG state directory, isolated by authenticated YouTrack account,
not just server hostname. A verified YouTrack account retains its existing
state across token renewal. Its initial authenticated login associates its
previous token-based state with the server's user identity; changing tokens
before that association cannot recover an unverified older identity. Successful writes clear their drafts; failed writes retain them for recovery. A new issue,
comment, work entry, or attachment whose server acknowledgement is missing is
marked **outcome unknown** across restarts.
No automatic repeat is attempted. Inspect the corresponding YouTrack work log
or attachments first, then use the issue's recovery action (the default is
`u`) and confirm before attempting the write again. For uncertain work entries,
open Track Time first; for attachments, use the issue view. The UI also
distinguishes work-type metadata still loading from an empty configured list
or a failed lookup. Downloaded attachments use private,
identity-scoped XDG cache entries and refresh on open. Linux image paste
uses packaged Wayland and X11 clipboard tools; macOS uses its native clipboard
interface.

The default `terminal` theme uses the terminal emulator's ANSI palette. Help
and secondary text remain readable without extra terminal dimming. Explicit
`linear`, `catppuccin`, `teams`, and `stylix` palettes remain supported.
Set `theme = "linear"` in managed settings, or `"theme": "linear"` in
`config.json`, to use the optional Linear-inspired dark palette. Markdown
uses a fixed renderer style without querying the terminal during input
handling; set `GLAMOUR_STYLE=light` for a light terminal if required.

### Source and maintenance

The code lives in `apps/tui` as a self-contained Go module. Vela packages it
with `buildGoModule`; the repository's single treefmt configuration formats Go
alongside its existing languages. `nix flake check` checks the package and Go
tests, and `go vet`, `staticcheck`, and `golangci-lint` check for errors.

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
