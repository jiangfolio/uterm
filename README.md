<div align="center">

# UTerm

**桌面 SSH 终端与文件管理**

Wails 3 · Vue 3 · SQLite · 主机、终端、SFTP、脚本片段

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Wails](https://img.shields.io/badge/Wails-3.2-DF0000)](https://v3.wails.io/)
[![Vue](https://img.shields.io/badge/Vue-3.5-brightgreen?logo=vue.js&logoColor=white)](https://vuejs.org/)
[![pnpm](https://img.shields.io/badge/pnpm-10-F69220?logo=pnpm&logoColor=white)](https://pnpm.io/)
[![License](https://img.shields.io/badge/License-GPL%20v3-blue.svg)](./LICENSE)

</div>

> 管理 SSH 主机，打开多标签终端，并在同一窗口里做 SFTP、脚本片段和本地终端。前端打进可执行文件，数据落在用户配置目录。

---

## 目录

- [界面预览](#界面预览)
- [特性](#特性)
- [技术栈](#技术栈)
- [目录结构](#目录结构)
- [环境依赖](#环境依赖)
- [快速开始](#快速开始)
- [构建](#构建)
- [说明](#说明)
- [许可证](#许可证)

## 界面预览

主机

![主机](docs/screenshots/hosts.png)

文件

![文件](docs/screenshots/sftp.png)

脚本片段

![脚本片段](docs/screenshots/snippets.png)

终端与 SFTP 分栏

![终端与 SFTP 分栏](docs/screenshots/terminal-sftp.png)

终端右侧脚本片段

![终端右侧脚本片段](docs/screenshots/terminal-snippets.png)

## 特性

- **主机**：分组、搜索、从 `~/.ssh/config` 导入；密码 / 私钥 / Agent 认证，连接前确认主机指纹
- **终端**：SSH 与本地 PTY 多标签，可拆到新窗口；复制粘贴、主题和字号
- **SFTP**：本地与远端左右分栏，隐藏文件开关独立；文本文件可用 CodeMirror 在线编辑
- **脚本片段**：左侧按「立刻执行 / 非立刻执行」管理；终端右侧栏可快速填入或执行
- **窗口**：主机标签常驻；设置、关于、主机编辑走独立窗口
- **AI Agent**：右侧栏对话面板目前是界面演示，模型和终端操作尚未接入

## 技术栈

| 层 | 选型 |
|----|------|
| 桌面 | Go · Wails 3 · GORM · SQLite · PTY / SSH / SFTP |
| 页面 | Vue 3 · TypeScript · Vite · Pinia · vue-i18n · xterm.js · CodeMirror 6 |
| 包管理 | pnpm |

## 目录结构

```text
main.go                 入口，嵌入 frontend/dist
internal/app            组装存储与各服务
internal/host           主机、分组、SSH 配置导入
internal/terminal       SSH / 本地终端
internal/sftp           本地与远端文件
internal/snippet        脚本片段
internal/store          SQLite 访问
internal/window         多窗口、标签、对话框
frontend/src            Vue 页面、布局与状态
docs/screenshots        README 界面截图
scripts/linux-env.sh    Linux 下补齐 wails3 与 GTK 开发环境
```

## 环境依赖

| 依赖 | 说明 |
|------|------|
| Go 1.26+ | 后端 |
| Node.js 与 pnpm | 前端，版本见 `frontend/package.json` |
| Wails 3 CLI | `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` |
| Linux 桌面库 | GTK 4、WebKitGTK 6；缺开发包时可走 `scripts/linux-env.sh` |

## 快速开始

```bash
cd frontend
pnpm install
cd ..

source ./scripts/linux-env.sh   # Linux 需要；macOS / Windows 可跳过
wails3 dev
```

开发模式会拉起前端热更新，并编译运行桌面窗口。

## 构建

```bash
source ./scripts/linux-env.sh
wails3 build
```

产物在 `bin/uterm`。`wails3 build` 会先构建前端再嵌入可执行文件。

## 许可证

本项目基于 [GNU General Public License v3.0](./LICENSE) 开源。
