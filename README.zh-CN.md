# UTerm

**Go 原生跨平台 SSH 终端与文件管理工具**，基于 [Viva](https://vivaui.dev) 构建。

[English](./README.md) | 简体中文

## 功能

- 主机：分组、搜索、从 SSH 配置导入；支持密码、私钥、SSH Agent，首次连接核对指纹。
- 终端：SSH 与本地终端，多标签、独立窗口，可调整字体。
- 文件：SFTP 左右分栏，支持上传、下载和文本编辑，隐藏文件开关。
- 脚本片段：保存常用命令，可执行或填入终端。
- Agent：右侧栏结合终端上下文排查，执行命令需确认，支持多模型与思考等级。

## 下载

预编译安装包见 [GitHub Releases](https://github.com/jiangfolio/uterm/releases)。

## 开始使用

需要 Go 1.26+。

```bash
go tool viva dev .     # 热重载
go tool viva build     # 构建到 build/
go tool viva package   # 打包安装包（见 go tool viva help package）
go test ./...
```

Linux 需要 Pango、Cairo，以及 GTK 3（Wayland）或 XCB（X11）；macOS 需要 Xcode 命令行工具。

## 许可证

Apache License 2.0。
