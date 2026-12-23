# ezmux

ezmux is a tmux navigator for macOS and Linux. It previews sessions and windows, and can create, rename, move, or delete them without leaving the popup.

## Install with TPM

With TPM installed, add ezmux to `~/.tmux.conf`:

```tmux
set -g @plugin 'tmux-plugins/tpm'
set -g @plugin 'nwassom/ezmux'
run '~/.tmux/plugins/tpm/tpm'
```

Keep TPM's initialization line at the bottom of the config. Reload tmux, then press `prefix+I` to install ezmux. TPM executes the plugin's `ezmux.tmux` entry point, which downloads and verifies the matching release binary. It supports Linux and macOS on `amd64` and `arm64`; `curl` or `wget` and `sha256sum` or `shasum` are required.

The default launch key is `prefix+w`, replacing tmux's built-in window chooser. Set `@ezmux-key` before TPM's initialization line to choose another key. The plugin checks for a newer release at most once every 24 hours when its script is loaded. It replaces the binary only after checksum verification; if the network is unavailable, the installed binary remains usable and the check retries the next day.

Optional tmux settings:

| Option | Default | Purpose |
| --- | --- | --- |
| `@ezmux-key` | `w` | Prefix key that opens ezmux |
| `@ezmux-hints` | on | Set to `off` to hide shortcut/workflow guidance; choices, names, errors, and deletion warnings remain visible |
| `@ezmux-background` | `#1e1e2e` | Popup background |
| `@ezmux-accent` | `#89dceb` | Accent and shortcut-key color |
| `@ezmux-selection-bg` | `#313244` | Selected-row background |
| `@ezmux-selection-fg` | `#cdd6f4` | Selected-row text color |
| `@ezmux-popup-width` | `85%` | Popup/floating pane width |
| `@ezmux-popup-height` | `80%` | Popup/floating pane height |

Sizes accept positive integers or percentages. Invalid values use the defaults. Example:

```tmux
set -g @ezmux-key 'e'
set -g @ezmux-hints 'off'
set -g @ezmux-accent '#89dceb'
set -g @ezmux-selection-bg '#313244'
set -g @ezmux-popup-width '90%'
```

## Controls

On open, ezmux selects the current tmux session and window. The `›` marker is ezmux's preview selection; `ACTIVE` identifies tmux's active window. Horizontal session navigation remembers each session's last highlighted window while the popup stays open.

- `h`/`l` or left/right: select a session; `j`/`k` or up/down: select a window.
- `Enter`: switch to the selected window; `0`–`9`: select a window by index.
- `c`, then `w` or `s`: create a window in the current session or a new session; type a name and press `Enter`.
- `d`, then `w` or `s`: choose a window or session to delete; review the warning and press `Enter` to confirm, or `Esc` to cancel.
- `m`: move the selected window; use `j`/`k` and `Enter`, or drag it with the mouse.
- `w`/`s`: rename the selected window/session; `Enter` saves and `Esc` cancels.
- Hover a session/window to preview it; click a window to switch. `q` or `Esc` closes the popup.

Deleting a session closes all its windows. Deleting its last window also ends the session. If a window is linked to multiple sessions, deleting it removes only its link from the selected session. Pane capture is read-only and limited to the last 100 lines.

## Build from source

Requires Go 1.26 or newer. From the repository:

```sh
mkdir -p bin
go build -o bin/ezmux ./cmd/ezmux
date +%s > bin/.ezmux-update-check
bash "$PWD/ezmux.tmux"
```

Then press `prefix+w` to open the local build. The timestamp prevents the launcher from replacing it with a release binary during its daily update check. ezmux requires tmux 3.2 or newer. On tmux 3.8+, it opens as a floating pane; older supported versions use a popup.

## Release

Push the changes to `main`, then publish a version tag:

```sh
git tag -a v1.0.0 -m "ezmux v1.0.0"
git push origin v1.0.0
```

GitHub Actions runs tests and `go vet` on Linux and macOS, then builds Linux/macOS binaries for amd64/arm64 with SHA-256 checksums and publishes a GitHub release. TPM downloads the latest published release, so the release must exist before other users can install ezmux.
