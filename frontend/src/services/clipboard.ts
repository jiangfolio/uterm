import { Clipboard } from "@wailsio/runtime";

/** 写入系统剪贴板，Wails 失败时回退浏览器接口。 */
export async function writeClipboard(text: string) {
  // 1. 优先走 Wails 原生剪贴板，避开 WebKitGTK 对 navigator.clipboard 的限制
  // 2. 原生失败再回退浏览器接口
  try {
    await Clipboard.SetText(text);
  } catch {
    await navigator.clipboard.writeText(text);
  }
}

/** 读取系统剪贴板文本。 */
export async function readClipboard() {
  // 1. 优先读取 Wails 原生剪贴板
  // 2. 失败时回退浏览器接口
  try {
    return String((await Clipboard.Text()) || "");
  } catch {
    return String((await navigator.clipboard.readText()) || "");
  }
}
