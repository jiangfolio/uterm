<div align="center">

<img src="build/appicon.png" alt="UTerm" width="128" />

# UTerm

**桌面 SSH 终端与文件管理**

[English](./README.md) | 简体中文

[![Release](https://img.shields.io/github/v/release/jiangfolio/uterm?display_name=tag&sort=semver)](https://github.com/jiangfolio/uterm/releases)
[![License](https://img.shields.io/github/license/jiangfolio/uterm)](./LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/jiangfolio/uterm)](./go.mod)
[![Wails](https://img.shields.io/badge/Wails-v3.2.0-DF0000?logo=wails&logoColor=white)](https://wails.io)
[![Platforms](https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-informational)](#下载)

</div>

---

## 功能

- 主机：分组、搜索，支持从本机 SSH 配置导入。认证方式包括密码、私钥和 SSH Agent。首次连接会核对主机指纹。
- 终端：SSH 与本地终端支持多标签，也可拆到新窗口。可调整字号和字体。
- 文件：SFTP 左右分栏，支持上传、下载和文本编辑。隐藏文件可单独开关。
- 脚本片段：常用命令可保存后执行，或仅填入终端。
- Agent：右侧栏可结合当前终端继续排查。执行命令前需要确认。可配置多个模型、上下文窗口和思考等级。

## 界面预览

| 主机 | 文件 |
| --- | --- |
| ![主机](docs/screenshots/hosts.png) | ![文件](docs/screenshots/sftp.png) |

| 脚本片段 | 终端 |
| --- | --- |
| ![脚本片段](docs/screenshots/snippets.png) | ![终端](docs/screenshots/terminal.png) |

| 终端与 SFTP 分栏 | 终端右侧脚本 |
| --- | --- |
| ![终端与 SFTP 分栏](docs/screenshots/terminal-sftp.png) | ![终端右侧脚本片段](docs/screenshots/terminal-snippets.png) |

| Agent | 外观设置 |
| --- | --- |
| ![Agent 面板](docs/screenshots/terminal-agent.png) | ![外观设置](docs/screenshots/settings-appearance.png) |

| Agent 设置 | |
| --- | --- |
| ![Agent 设置](docs/screenshots/settings-agent.png) | |

## 下载

预编译安装包发布在 [GitHub Releases](https://github.com/jiangfolio/uterm/releases)：

- Linux：amd64 与 arm64 的 `.deb`、`.rpm`
- Windows：amd64 与 arm64 安装包
- macOS：universal 磁盘镜像

## 赞助喝杯咖啡

如果 UTerm 帮你省了时间，欢迎扫码请我喝杯咖啡。

<p align="center">
  <img src="docs/sponsor-wechat.png" alt="赞助喝杯咖啡" width="240" />
</p>

## 开始使用

准备好 Go、Node.js 和 pnpm 后：

```bash
cd frontend
pnpm install
cd ..

source ./scripts/linux-env.sh   # Linux 需要；macOS / Windows 可跳过
wails3 dev
```

打包：

```bash
source ./scripts/linux-env.sh
wails3 build
```

程序会出现在 `bin/uterm`。

Linux 需要 GTK 4 和 WebKitGTK 6。若本机缺少开发包，可用仓库里的 `scripts/linux-env.sh` 补齐环境。Wails 命令可通过 `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` 安装。

## 许可证

本项目基于 [GNU General Public License v3.0](./LICENSE) 开源。
