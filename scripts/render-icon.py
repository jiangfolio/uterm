#!/usr/bin/env python3
"""把白色主题的提示符图标绘成应用 PNG，并生成各平台图标。"""

from __future__ import annotations

import pathlib
import shutil
import subprocess
import sys

from PIL import Image, ImageDraw


SIZE = 1024


def rounded_mask(size: int, box: tuple[int, int, int, int], radius: int) -> Image.Image:
    """生成圆角矩形遮罩。"""
    mask = Image.new("L", (size, size), 0)
    ImageDraw.Draw(mask).rounded_rectangle(box, radius=radius, fill=255)
    return mask


def draw_icon() -> Image.Image:
    """绘制 1024 应用图标。"""
    # 1. 画透明画布和白色圆角底板
    # 2. 画深色提示符与下划线光标
    canvas = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    plate = Image.new("RGBA", (SIZE, SIZE), (255, 255, 255, 255))
    canvas.paste(plate, mask=rounded_mask(SIZE, (64, 64, 960, 960), 196))

    overlay = Image.new("RGBA", (SIZE, SIZE), (0, 0, 0, 0))
    draw = ImageDraw.Draw(overlay)
    draw.rounded_rectangle((80, 80, 944, 944), radius=180, outline=(208, 215, 222, 255), width=10)
    draw.line([(292, 332), (508, 512), (292, 692)], fill=(31, 35, 40, 255), width=76, joint="curve")
    draw.rounded_rectangle((548, 644, 744, 692), radius=12, fill=(31, 35, 40, 255))
    return Image.alpha_composite(canvas, overlay)


def generate_platform_icons(root: pathlib.Path) -> None:
    """调用 wails3 生成 ico、icns 和 Linux 图标。"""
    wails = shutil.which("wails3")
    if not wails:
        raise SystemExit("需要 wails3 才能生成平台图标")
    subprocess.run(
        [
            wails,
            "generate",
            "icons",
            "-input",
            "appicon.png",
            "-macfilename",
            "darwin/icons.icns",
            "-windowsfilename",
            "windows/icon.ico",
            "-iconcomposerinput",
            "appicon.icon",
            "-macassetdir",
            "darwin",
            "-linuxoutputdir",
            "linux/icons",
            "-linuxsizes",
            "16,32,48,64,128,256,512",
        ],
        cwd=root / "build",
        check=True,
    )


def main() -> None:
    """写出 PNG 并刷新平台图标。"""
    root = pathlib.Path(__file__).resolve().parent.parent
    icon = draw_icon()
    icon.save(root / "build" / "appicon.png", format="PNG")
    generate_platform_icons(root)


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as err:
        sys.exit(err.returncode)
