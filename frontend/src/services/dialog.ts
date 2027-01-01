import { Events } from "@wailsio/runtime";
import { hostsApi, windowApi } from "@/services/api";
import { i18n } from "@/i18n";
import { useAppDialogStore } from "@/stores/appDialog";
import { useHostEditorStore } from "@/stores/hostEditor";
import { useSnippetEditorStore } from "@/stores/snippetEditor";
import { useHostPickerStore } from "@/stores/hostPicker";
import { useWindowStore } from "@/stores/window";

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

const opening = new Map<string, Promise<string>>();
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

/** 输入弹窗，取消时返回 null。盖在当前窗口上，不再另开系统窗口。 */
export async function promptDialog(title: string, value = "", validate: any = null) {
  return useAppDialogStore().prompt(title, value, validate);
}

/** 密码弹窗，密文输入，取消时返回 null。 */
export async function passwordDialog(title: string, message = "") {
  return useAppDialogStore().password(title, message);
}

/** 确认弹窗。盖在当前窗口上，不再另开系统窗口。 */
export async function confirmDialog(title: string, message: string, danger = false, labels: any = null) {
  return useAppDialogStore().confirm(title, message, danger, labels);
}

/** 同名冲突弹窗：覆盖 / 跳过 / 取消。 */
export async function conflictDialog(title: string, message: string) {
  return useAppDialogStore().conflict(title, message);
}

/** 更新提示：跳过这个版本 / 前往更新。 */
export async function updateDialog(title: string, message: string, labels: any = null) {
  return useAppDialogStore().updatePrompt(title, message, labels);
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

/** 在当前窗口编辑脚本片段，取消或保存后返回。不再另开系统窗口。 */
export async function openSnippetEditor(snippet: any, title: string) {
  return useSnippetEditorStore().show(snippet || {}, title);
}

/** 在当前窗口编辑主机，取消或保存后返回。不再另开系统窗口。 */
export async function openHostEditor(host: any, title: string) {
  return useHostEditorStore().show(host || {}, title);
}

/** 在当前窗口选择一台主机，取消时返回空。 */
export async function pickHost(title: string) {
  // 1. 先拉全量主机，避免沿用当前窗口的搜索过滤
  // 2. 在当前窗口打开选择层，不再创建系统弹窗
  let hostList: any[] = [];
  try {
    hostList = ((await hostsApi.ListHosts("")) || []) as any[];
  } catch (err: any) {
    console.error(err?.message || "加载主机失败");
  }
  return useHostPickerStore().show(title, hostList);
}

/** 在主窗口打开设置页，已打开则切到该标签。 */
export async function openSettingsWindow() {
  const win = useWindowStore();
  await win.openKind("settings", i18n.global.t("tab.settings"));
}

/** 在主窗口打开关于页，已打开则切到该标签。 */
export async function openAboutWindow() {
  const win = useWindowStore();
  await win.openKind("about", i18n.global.t("tab.about"));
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
