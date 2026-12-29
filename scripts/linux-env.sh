#!/usr/bin/env bash
# 保证当前 shell 能找到 go install 安装的 wails3。
GO_BIN="${GOBIN:-${GOPATH:-$HOME/go}/bin}"
case ":$PATH:" in
  *":${GO_BIN}:"*) ;;
  *) export PATH="${GO_BIN}:$PATH" ;;
esac

# 若系统未安装 GTK4 开发包，则回退到用户目录下的解压头文件。
SYSROOT="${HOME}/.local/uterm-sysroot"
LIBDIR="${SYSROOT}/usr/lib/x86_64-linux-gnu"
if [[ -d "${SYSROOT}/usr/include/gtk-4.0" ]]; then
  # 开发包软链需要系统运行库才能完成链接
  for name in libgtk-4.so.1 libwebkitgtk-6.0.so.4 libjavascriptcoregtk-6.0.so.1 libvulkan.so.1 libgraphene-1.0.so.0; do
    if [[ ! -e "${LIBDIR}/${name}" && -e "/usr/lib/x86_64-linux-gnu/${name}" ]]; then
      ln -s "/usr/lib/x86_64-linux-gnu/${name}" "${LIBDIR}/${name}"
    fi
  done
  export PKG_CONFIG_PATH="${SYSROOT}/usr/lib/x86_64-linux-gnu/pkgconfig:${SYSROOT}/usr/lib/pkgconfig:${SYSROOT}/usr/share/pkgconfig:${PKG_CONFIG_PATH:-}"
  export LIBRARY_PATH="${SYSROOT}/usr/lib/x86_64-linux-gnu:${LIBRARY_PATH:-}"
  export LD_LIBRARY_PATH="${SYSROOT}/usr/lib/x86_64-linux-gnu:${LD_LIBRARY_PATH:-}"
  export CGO_LDFLAGS="-L${SYSROOT}/usr/lib/x86_64-linux-gnu ${CGO_LDFLAGS:-}"
fi
