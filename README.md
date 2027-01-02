# UTerm

**Native cross-platform SSH terminal and file manager**, built with Go and [Viva](https://vivaui.dev).

English | [简体中文](./README.zh-CN.md)

## Features

- Hosts: group/search, import from SSH config; password, key and SSH Agent auth with fingerprint verification.
- Terminal: SSH and local shells, multiple tabs, detachable windows, adjustable font.
- Files: dual-pane SFTP upload, download and text editing; hidden files toggle.
- Snippets: save commands, run them or insert into the terminal.
- Agent: right-side panel with terminal context, command confirmation, multiple models and thinking levels.

## Download

Prebuilt installers are on [GitHub Releases](https://github.com/jiangfolio/uterm/releases).

## Getting started

Requires Go 1.26+.

```bash
go tool viva dev .     # hot reload
go tool viva build     # release program in build/
go tool viva package   # installers (see: go tool viva help package)
go test ./...
```

Linux needs Pango, Cairo, and GTK 3 (Wayland) or XCB (X11). macOS needs Xcode command-line tools.

## License

Apache License 2.0.
