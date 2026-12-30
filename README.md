<div align="center">

# UTerm

**Desktop SSH terminal and file manager**

English | [简体中文](./README.zh-CN.md)

[![Release](https://img.shields.io/github/v/release/jiangbyte/uterm?display_name=tag&sort=semver)](https://github.com/jiangbyte/uterm/releases)
[![License](https://img.shields.io/github/license/jiangbyte/uterm)](./LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/jiangbyte/uterm)](./go.mod)
[![Wails](https://img.shields.io/badge/Wails-v3.2.0-DF0000?logo=wails&logoColor=white)](https://wails.io)
[![Release workflow](https://github.com/jiangbyte/uterm/actions/workflows/release.yml/badge.svg)](https://github.com/jiangbyte/uterm/actions/workflows/release.yml)
[![Platforms](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-informational)](#download)
[![Downloads](https://img.shields.io/github/downloads/jiangbyte/uterm/total)](https://github.com/jiangbyte/uterm/releases)
[![Stars](https://img.shields.io/github/stars/jiangbyte/uterm?style=flat)](https://github.com/jiangbyte/uterm/stargazers)

</div>

---

## Features

- Hosts: group and search saved hosts, or import them from the local SSH config. Authentication supports passwords, private keys, and SSH Agent. The first connection verifies the host fingerprint.
- Terminal: SSH and local shells support multiple tabs and can be detached into a new window. Font family and size are adjustable.
- Files: dual-pane SFTP with upload, download, and text editing. Hidden files can be shown or hidden independently.
- Snippets: save frequently used commands, then run them or insert them into the terminal.
- Agent: a right-side panel can continue troubleshooting from the current terminal. Commands require confirmation before they run. Multiple models, context windows, and thinking levels can be configured.

## Screenshots

Hosts

![Hosts](docs/screenshots/hosts.png)

File transfer

![Files](docs/screenshots/sftp.png)

Snippets

![Snippets](docs/screenshots/snippets.png)

Manage files beside the terminal

![Terminal with SFTP split](docs/screenshots/terminal-sftp.png)

Run snippets from the terminal sidebar

![Terminal snippets](docs/screenshots/terminal-snippets.png)

## Download

Prebuilt installers are published on [GitHub Releases](https://github.com/jiangbyte/uterm/releases):

- Linux: `.deb` and `.rpm` for amd64 and arm64
- Windows: installer for amd64 and arm64
- macOS: universal disk image

## Sponsor

If UTerm saved you time, you can buy me a coffee.

<p align="center">
  <img src="docs/sponsor-wechat.png" alt="Sponsor via WeChat" width="240" />
</p>

## Getting started

Install Go, Node.js, and pnpm, then:

```bash
cd frontend
pnpm install
cd ..

source ./scripts/linux-env.sh   # Linux only; skip on macOS / Windows
wails3 dev
```

Package a build:

```bash
source ./scripts/linux-env.sh
wails3 build
```

The binary is written to `bin/uterm`.

Linux requires GTK 4 and WebKitGTK 6. If the development packages are missing, `scripts/linux-env.sh` can fill in the local environment. Install the Wails CLI with `go install github.com/wailsapp/wails/v3/cmd/wails3@latest`.

## License

This project is licensed under the [GNU General Public License v3.0](./LICENSE).
