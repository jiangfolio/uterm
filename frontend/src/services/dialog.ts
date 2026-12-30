import { Events } from "@wailsio/runtime";
import { hostsApi, windowApi } from "@/services/api";

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

const opening = new Map<string, Promise<string>>();
let settingsOpening: Promise<void> | null = null;
let aboutOpening: Promise<void> | null = null;
let sftpOpening: Promise<void> | null = null;

/** 串行化同类弹窗的打开请求，避免连点同时创建多个系统窗口。 */
async function openDialogWindow(spec: any) {
  const kind = String(spec?.kind || "");
  while (opening.has(kind)) {
    await opening.get(kind);
  }
  const task = windowApi.OpenDialog(spec).finally(() => {
    if (opening.get(kind) === task) {
      opening.delete(kind);
    }
  });
  opening.set(kind, task);
  return task;
}

/** 打开独立弹窗并等待结果。同类已打开时复用窗口并刷新内容。 */
export async function openDialog(spec: any) {
  // 1. 先监听结果，避免窗口瞬间关闭丢事件
  // 2. 创建或复用系统弹窗
  // 3. 等到对应 dialog_id 的回传
  let dialogId = "";
  const pending: any[] = [];
  let settled = false;
  const result = new Promise<any>((resolve) => {
    const off = Events.On("dialog:result", (ev: any) => {
      const data = eventData(ev) || {};
      if (!dialogId) {
        pending.push(data);
        return;
      }
      if (data.dialog_id === dialogId && !settled) {
        settled = true;
        off();
        resolve(data);
      }
    });
    void openDialogWindow(spec)
      .then((id) => {
        dialogId = id;
        const hit = pending.find((item) => item.dialog_id === id);
        if (hit && !settled) {
          settled = true;
          off();
          resolve(hit);
        }
      })
      .catch((err) => {
        if (!settled) {
          settled = true;
          off();
          resolve({ ok: false, error: err?.message || "dialog failed" });
        }
      });
  });
  return result;
}

/** 输入弹窗，取消时返回 null。 */
export async function promptDialog(title: string, value = "") {
  const result = await openDialog({
    kind: "prompt",
    title,
    payload: JSON.stringify({ value, placeholder: title }),
  });
  if (!result?.ok) {
    return null;
  }
  return String(result.value || "");
}

/** 确认弹窗。 */
export async function confirmDialog(title: string, message: string, danger = false) {
  const result = await openDialog({
    kind: "confirm",
    title,
    payload: JSON.stringify({ message, danger }),
  });
  return Boolean(result?.ok);
}

/** 打开 SFTP 在线编辑窗口。 */
export async function openFileEditor(file: any, title: string) {
  await openDialog({
    kind: "file_editor",
    title,
    payload: JSON.stringify(file || {}),
    width: 960,
    height: 680,
  });
}

/** 打开脚本片段编辑窗口。 */
export async function openSnippetEditor(snippet: any, title: string) {
  await openDialog({
    kind: "snippet_editor",
    title,
    payload: JSON.stringify(snippet || {}),
    width: 560,
    height: 460,
  });
}

/** 打开主机编辑窗口。 */
export async function openHostEditor(host: any, title: string) {
  await openDialog({
    kind: "host_editor",
    title,
    payload: JSON.stringify(host || {}),
    width: 700,
    height: 520,
  });
}

/** 选择一台主机，取消时返回空。 */
export async function pickHost(title: string) {
  // 1. 先拉全量主机，避免沿用当前窗口的搜索过滤
  // 2. 把列表放进弹窗载荷，选择窗口可立刻渲染
  let hostList: any[] = [];
  try {
    hostList = ((await hostsApi.ListHosts("")) || []) as any[];
  } catch (err: any) {
    console.error(err?.message || "加载主机失败");
  }
  const result = await openDialog({
    kind: "host_picker",
    title,
    payload: JSON.stringify({ hosts: hostList }),
    width: 480,
    height: 500,
  });
  if (!result?.ok) {
    return "";
  }
  return String(result.value || "");
}

/** 打开独立设置窗口。 */
export async function openSettingsWindow() {
  if (settingsOpening) {
    await settingsOpening;
    return;
  }
  settingsOpening = windowApi.OpenSettings().finally(() => {
    settingsOpening = null;
  });
  await settingsOpening;
}

/** 打开独立关于窗口。 */
export async function openAboutWindow() {
  if (aboutOpening) {
    await aboutOpening;
    return;
  }
  aboutOpening = windowApi.OpenAbout().finally(() => {
    aboutOpening = null;
  });
  await aboutOpening;
}

/** 打开独立 SFTP 窗口；可带当前终端主机。 */
export async function openSftpWindow(hostId = "") {
  if (sftpOpening) {
    await sftpOpening;
    return;
  }
  sftpOpening = windowApi.OpenSftp(hostId).finally(() => {
    sftpOpening = null;
  });
  await sftpOpening;
}
