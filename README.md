# RimeRelay

A keyboard-first unified inbox for Beeper Desktop on Linux. Preview conversations side by side, read in focus mode, and pick attachments without leaving the terminal.

![RimeRelay in WezTerm displaying a mountain image inline in a synthetic chat](docs/rimerelay.webp)

RimeRelay is an independent fork of [Tazik Shahjahan’s beeper-tui](https://github.com/taziksh/beeper-tui). It uses Beeper Desktop’s local API for account access, messaging and live updates. The `rime` executable does not start the upstream assistant or its background contact sweep.

This repository preserves the original project's history and [MIT licence](LICENSE) independently of GitHub's fork network. Run `rime --credits` to read the upstream attribution and licence offline, without connecting to Beeper.

## Install

Use Go 1.26.5 or newer and put `~/.local/bin` on your PATH. Installation creates `rimerelay` and the `rime` shortcut there. Check for existing commands with those names first.

```sh
make install
rime
```

Open Beeper Desktop, sign in, and enable its Desktop API. By default RimeRelay reads the existing `application beeper-tui` token from the desktop keyring using `secret-tool`. To set one up in Fish, create a token in Beeper’s approved connections settings, then run:

```fish
read -s -P 'Beeper token: ' token
printf %s "$token" | secret-tool store --label='Beeper TUI' application beeper-tui
set -e token
```

This keyring entry is shared with `beep`. Never commit tokens, personal messages or screenshots of your inbox. If Desktop is closed, the launcher looks for `~/AppImages/beeper.appimage` and a systemd user session. Otherwise start Desktop manually.

## Controls

| Where | Keys |
| --- | --- |
| Inbox | `j` / `k` move, `l` or Enter opens and marks read, `p` toggles preview, `[` / `]` change tabs, `/` searches, `a` archives |
| Reader | `h` back, `z` focus, `i` compose, `r` react, `v` select, `y` copy |
| Media | `a` attach with Yazi, `f` image viewer, Space play, `s` save to Downloads, `o` open externally |
| Compose | Ctrl+T files, Ctrl+V clipboard PNG, Enter send, Esc discard |
| Navigation | `?` help, `:` or Ctrl+P commands, `gg` / `G` first / last |

Open a conversation in WezTerm to see inline images. Bubble Tea detects terminal graphics support and falls back to coloured cells on text-only terminals. A multiplexer can limit graphics support; try a direct WezTerm pane. Press `f` for a larger view. Use `wl-clipboard` for clipboard actions, Yazi for file picking and mpv for playback. Media availability depends on the connected network.

The aurora along the top divider follows navigation, then settles. Run `env RIME_REDUCE_MOTION=1 rime` to disable movement and loading animations.

## Development

Run `go test ./internal/ui ./internal/api` for the interface and API checks. For an isolated inbox, run `make stub` in one terminal and the following in another:

```sh
env BEEPER_API_BASE_URL=http://127.0.0.1:23374 BEEPER_ACCESS_TOKEN=stub go run ./cmd/rimerelay
```

The original Go module path is retained for upstream compatibility. See [LICENSE](LICENSE) for the MIT license and original attribution.
