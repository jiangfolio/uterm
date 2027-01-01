import { settingsApi } from "@/services/api";

const prefKeys = [
  "uterm.update.skipped",
  "uterm.agent.mode",
  "uterm.agent.agent_mode",
  "uterm.agent.chats",
  "uterm.sftp.split",
  "uterm.sftp.show_hidden",
  "uterm.sftp.show_hidden_local",
  "uterm.sftp.show_hidden_remote",
  "uterm.sftp.cols",
  "uterm.term.sftp.height",
  "uterm.rail.agent.width",
  "uterm.term.cmdbar",
  "uterm.monitor.panels",
  "uterm.docker.host",
];

const cache = new Map<string, string>();
const writes = new Map<string, Promise<void>>();
let loadTask: Promise<void> | null = null;
let loaded = false;

/** 判断对话记录里是否已有用户提问。 */
function chatHasHistory(raw: string) {
  try {
    const list = JSON.parse(raw || "[]");
    return (
      Array.isArray(list) &&
      list.some((chat: any) => (chat?.messages || []).some((item: any) => item?.role === "user" && item?.text))
    );
  } catch {
    return false;
  }
}

/** 启动早期 WebView 本地存储可能尚未可读，等到能扫到旧键或超时。 */
async function waitLocalStorage() {
  // 1. 已能读到旧偏好则立即返回
  // 2. 否则短间隔重试，避免启动过早漏迁
  for (let i = 0; i < 20; i += 1) {
    if (prefKeys.some((key) => localStorage.getItem(key))) {
      return;
    }
    await new Promise((resolve) => window.setTimeout(resolve, 50));
  }
}

/** 等到设置接口可用，避免窗口刚创建时调用失败。 */
async function waitPrefsApi() {
  // 1. 反复探测 ListPrefs
  // 2. 成功即返回
  // 3. 超时后仍继续，由后续加载自行失败降级
  for (let i = 0; i < 40; i += 1) {
    try {
      await settingsApi.ListPrefs();
      return;
    } catch {
      await new Promise((resolve) => window.setTimeout(resolve, 50));
    }
  }
}

/** 从 SQLite 加载界面偏好；旧的 WebView 本地记录只迁移一次。force 时再扫一遍本地残留。 */
export async function loadPrefs(force = false) {
  // 1. 已在加载则等待同一次结果；强制刷新时重新迁移本地残留
  // 2. 等接口就绪后读取个人目录数据库里的偏好
  // 3. 库中没有、或对话库记录是空壳而本地仍有历史时，迁入 SQLite 后删除本地副本
  // 4. 清掉已废弃的 uterm 本地键
  if (force) {
    loaded = false;
  }
  if (loaded) {
    return;
  }
  if (loadTask) {
    await loadTask;
    return;
  }
  loadTask = (async () => {
    await waitPrefsApi();
    await waitLocalStorage();
    let remote: any = {};
    try {
      remote = (await settingsApi.ListPrefs()) || {};
    } catch (err: any) {
      console.error(err?.message || "读取偏好失败");
      return;
    }
    for (const key of prefKeys) {
      const dbValue = String(remote?.[key] ?? "");
      const localValue = localStorage.getItem(key);
      const useLocalChats =
        key === "uterm.agent.chats" && Boolean(localValue) && !chatHasHistory(dbValue) && chatHasHistory(String(localValue));
      if (dbValue && !useLocalChats) {
        cache.set(key, dbValue);
        localStorage.removeItem(key);
        continue;
      }
      if (localValue == null || localValue === "") {
        if (dbValue) {
          cache.set(key, dbValue);
        }
        continue;
      }
      cache.set(key, localValue);
      try {
        await settingsApi.SetPref(key, localValue);
        localStorage.removeItem(key);
      } catch (err: any) {
        console.error(err?.message || "迁移偏好失败");
      }
    }
    const stale: string[] = [];
    for (let i = 0; i < localStorage.length; i += 1) {
      const key = String(localStorage.key(i) || "");
      if (key.startsWith("uterm.") && !prefKeys.includes(key)) {
        stale.push(key);
      }
    }
    stale.forEach((key) => localStorage.removeItem(key));
    loaded = true;
  })();
  try {
    await loadTask;
  } finally {
    loadTask = null;
  }
}

/** 读取已加载的界面偏好，没有记录时返回空字符串。 */
export function getPref(key: string) {
  return String(cache.get(key) || "");
}

/** 写入界面偏好到 SQLite，同一键按提交顺序落盘。 */
export function setPref(key: string, value: string) {
  // 1. 先更新内存缓存，界面立即生效
  // 2. 同一键串行写入，避免后发请求被旧值覆盖
  // 3. 失败只记日志，不回写 localStorage
  const next = String(value ?? "");
  cache.set(key, next);
  const prev = writes.get(key) || Promise.resolve();
  const task = prev
    .catch(() => undefined)
    .then(async () => {
      await settingsApi.SetPref(key, cache.get(key) || "");
    })
    .catch((err: any) => {
      console.error(err?.message || "保存偏好失败");
    });
  writes.set(key, task);
  return task;
}
