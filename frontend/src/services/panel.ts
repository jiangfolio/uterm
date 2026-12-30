import { Events, Window } from "@wailsio/runtime";
import { windowApi } from "@/services/api";

/** 当前 WebView 对应的系统窗口名。 */
export function currentWindowName() {
  const params = new URLSearchParams(window.location.search);
  return params.get("dialog_id") || params.get("panel") || params.get("window_id") || "main";
}

/** 页面就绪后再显示窗口，避免先看到空白壳。 */
export async function revealCurrentWindow() {
  // 1. 显示并聚焦当前窗口
  // 2. 通知后端此后再次打开可直接复用
  try {
    await Window.Show();
    await Window.UnMinimise();
    await Window.Focus();
  } catch (err: any) {
    console.error(err?.message || "显示窗口失败");
  }
  try {
    await windowApi.MarkPanelReady(currentWindowName());
  } catch (err: any) {
    console.error(err?.message || "标记窗口就绪失败");
  }
}

/** 关闭辅助窗口时隐藏，保留已加载页面。 */
export async function hidePanelWindow() {
  await Window.Hide();
}

/** 窗口再次显示时刷新内容。 */
export function onPanelShow(handler: (name?: string) => void) {
  return Events.On("panel:show", (ev: any) => {
    const name = ev && typeof ev === "object" && "data" in ev ? ev.data : ev;
    handler(String(name || ""));
  });
}
