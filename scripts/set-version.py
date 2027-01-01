#!/usr/bin/env python3
"""按发布版本改写打包元数据。"""

from __future__ import annotations

import pathlib
import re
import sys


def replace_once(path: pathlib.Path, pattern: str, repl: str) -> None:
    """替换文件中第一处版本字段，找不到就失败。"""
    text = path.read_text(encoding="utf-8")
    next_text, count = re.subn(pattern, repl, text, count=1)
    if count != 1:
        raise SystemExit(f"{path}: 未找到版本字段 {pattern}")
    path.write_text(next_text, encoding="utf-8")


def replace_all(path: pathlib.Path, pattern: str, repl: str) -> None:
    """替换文件中全部版本字段，找不到就失败。"""
    text = path.read_text(encoding="utf-8")
    next_text, count = re.subn(pattern, repl, text)
    if count < 1:
        raise SystemExit(f"{path}: 未找到版本字段 {pattern}")
    path.write_text(next_text, encoding="utf-8")


def main() -> None:
    """读取版本号并同步到构建配置、安装包元数据和关于页。"""
    # 1. 校验版本号形态
    # 2. 改写各平台打包元数据
    # 3. 同步关于页展示版本
    if len(sys.argv) != 2:
        raise SystemExit("用法: scripts/set-version.py <version>")
    version = sys.argv[1].strip().lstrip("v")
    if not re.fullmatch(r"\d+\.\d+\.\d+", version):
        raise SystemExit(f"版本号必须是 x.y.z，当前为 {version}")

    root = pathlib.Path(__file__).resolve().parent.parent
    replace_once(root / "build/config.yml", r'version: "[^"]+"', f'version: "{version}"')
    replace_once(root / "build/linux/nfpm/nfpm.yaml", r'version: "[^"]+"', f'version: "{version}"')
    replace_all(root / "build/windows/info.json", r'"(file_version|product_version|FileVersion|ProductVersion)": "[^"]+"', rf'"\1": "{version}"')
    for plist in (root / "build/darwin/Info.plist", root / "build/darwin/Info.dev.plist"):
        replace_once(
            plist,
            r"(<key>CFBundleVersion</key>\s*<string>)[^<]+(</string>)",
            rf"\g<1>{version}\g<2>",
        )
        replace_once(
            plist,
            r"(<key>CFBundleShortVersionString</key>\s*<string>)[^<]+(</string>)",
            rf"\g<1>{version}\g<2>",
        )
    replace_once(root / "build/windows/nsis/wails_tools.nsh", r'!define INFO_PRODUCTVERSION "[^"]+"', f'!define INFO_PRODUCTVERSION "{version}"')
    replace_once(root / "internal/version/version.go", r'Current = "[^"]+"', f'Current = "{version}"')
    replace_once(root / "frontend/src/modules/about/AboutView.vue", r'fallbackVersion = "[^"]+"', f'fallbackVersion = "{version}"')
    replace_once(root / "frontend/src/stores/update.ts", r'fallbackVersion = "[^"]+"', f'fallbackVersion = "{version}"')
    print(version)


if __name__ == "__main__":
    main()
