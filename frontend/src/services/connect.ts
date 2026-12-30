import { terminalApi } from "@/services/api";
import { i18n } from "@/i18n";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";

const minConnectingMs = 420;
const jobs = new Map<string, { cancelled: boolean }>();

/** 连接太快时也停留一会儿，避免界面直接跳进终端。 */
function waitRemain(started: number) {
  const remain = minConnectingMs - (Date.now() - started);
  if (remain <= 0) {
    return Promise.resolve();
  }
  return new Promise((resolve) => {
    window.setTimeout(resolve, remain);
  });
}

/** 预取终端页面，连接完成时可以直接挂上 xterm。 */
function prefetchTerminal() {
  void import("@/modules/terminal/TerminalView.vue");
}

/** 标签已关闭则取消这次连接，并回收可能已经建立的会话。 */
async function abandonIfClosed(tabId: string, sessionId: string) {
  const win = useWindowStore();
  const job = jobs.get(tabId);
  const alive = win.tabs.some((item) => item.id === tabId);
  if (alive && !job?.cancelled) {
    return false;
  }
  if (sessionId) {
    try {
      await terminalApi.CloseSession(sessionId);
    } catch (err: any) {
      console.error(err?.message || "关闭已取消的会话失败");
    }
  }
  return true;
}

/** 在已有或新建的加载标签上完成一次打开会话。 */
async function openWithConnecting(tab: any, opener: () => Promise<any>, failText: string) {
  // 1. 预取终端页，并登记可取消任务
  // 2. 等待后端开会话，同时保证加载态至少停留一小段时间
  // 3. 若标签已关掉则回收会话；成功则切入终端，失败则留在当前页
  const win = useWindowStore();
  prefetchTerminal();
  const job = { cancelled: false };
  jobs.set(tab.id, job);
  const started = Date.now();
  try {
    const opened = await opener();
    await waitRemain(started);
    if (await abandonIfClosed(tab.id, opened?.session_id || "")) {
      return;
    }
    await win.finishConnecting(tab.id, opened);
  } catch (err: any) {
    await waitRemain(started);
    if (await abandonIfClosed(tab.id, "")) {
      return;
    }
    win.failConnecting(tab.id, err?.message || failText);
  } finally {
    jobs.delete(tab.id);
  }
}

/** 连接一台主机：先进入加载页，再打开 SSH 终端。 */
export async function connectHost(host: any, tabId = "") {
  const win = useWindowStore();
  const hosts = useHostsStore();
  if (!host?.id) {
    return;
  }
  let tab = tabId ? win.tabs.find((item) => item.id === tabId) : null;
  if (tab) {
    win.markConnecting(tab.id);
  } else {
    tab = win.openConnecting({
      title: host.name,
      host_id: host.id,
      os_id: host.os_id,
      address: host.address,
      username: host.username,
      port: host.port,
    });
  }
  await openWithConnecting(
    tab,
    () => terminalApi.OpenSSH(host.id, win.windowId, 80, 24),
    i18n.global.t("hosts.connectFailed"),
  );
  if (win.tabs.some((item) => item.id === tab.id && item.session_id)) {
    await hosts.load();
  }
}

/** 打开本地终端，同样先走加载页。 */
export async function connectLocal(tabId = "") {
  const win = useWindowStore();
  let tab = tabId ? win.tabs.find((item) => item.id === tabId) : null;
  if (tab) {
    win.markConnecting(tab.id);
  } else {
    tab = win.openConnecting({
      title: i18n.global.t("nav.local"),
      host_id: "",
      address: "",
      username: "",
      port: 0,
    });
  }
  await openWithConnecting(
    tab,
    () => terminalApi.OpenLocal(win.windowId, 80, 24),
    i18n.global.t("terminal.localFailed"),
  );
}

/** 加载失败后按原主机或本地终端重试。 */
export async function retryConnecting(tab: any) {
  if (!tab?.id) {
    return;
  }
  if (tab.host_id) {
    const hosts = useHostsStore();
    const host = hosts.hosts.find((item) => item.id === tab.host_id) || {
      id: tab.host_id,
      name: tab.title,
      os_id: tab.connect_os_id,
      address: tab.connect_address,
      username: tab.connect_username,
      port: tab.connect_port,
    };
    await connectHost(host, tab.id);
    return;
  }
  await connectLocal(tab.id);
}

/** 关闭加载中的标签时标记取消，避免连上后留下孤儿会话。 */
export function cancelConnecting(tabId: string) {
  const job = jobs.get(tabId);
  if (job) {
    job.cancelled = true;
  }
}
