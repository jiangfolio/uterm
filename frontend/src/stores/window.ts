import { defineStore } from "pinia";
import { terminalApi, windowApi } from "@/services/api";
import { i18n } from "@/i18n";
import type { TabItem, WindowState } from "@/types/models";

function newTab(kind: string, title: string, extra: Partial<TabItem> = {}): TabItem {
  return {
    id: crypto.randomUUID().replace(/-/g, ""),
    kind,
    title,
    session_id: extra.session_id || "",
    host_id: extra.host_id || "",
  };
}

/** 保证主机标签存在且排在最前。 */
function ensureHostsTab(tabs: TabItem[]) {
  const hosts = tabs.find((item) => item.kind === "vaults");
  const rest = tabs.filter((item) => item.kind !== "vaults");
  if (hosts) {
    return [hosts, ...rest];
  }
  return [newTab("vaults", i18n.global.t("tab.hosts")), ...rest];
}

/** 主机标签常驻，不允许关闭。 */
function isPinnedTab(tab: TabItem | null | undefined) {
  return tab?.kind === "vaults";
}

/** 当前窗口的标签状态。 */
export const useWindowStore = defineStore("window", {
  state: () => ({
    windowId: "main",
    platform: "linux",
    tabs: [] as TabItem[],
    activeTabId: "",
    toast: "",
    closedSessions: {} as Record<string, boolean>,
  }),
  getters: {
    activeTab(state) {
      return state.tabs.find((item) => item.id === state.activeTabId) || null;
    },
    /** 主窗口才是完整工作台；拆出的窗口只显示终端。 */
    workspace(state) {
      return state.windowId === "main";
    },
  },
  actions: {
    /** 独立面板窗口只需要平台信息。 */
    async bootstrapPanel() {
      const params = new URLSearchParams(window.location.search);
      this.windowId = params.get("window_id") || params.get("dialog_id") || params.get("panel") || "panel";
      this.platform = await windowApi.Platform();
    },
    /** 初始化窗口 ID、平台和标签。 */
    async bootstrap() {
      const params = new URLSearchParams(window.location.search);
      this.windowId = params.get("window_id") || "main";
      this.platform = await windowApi.Platform();
      const pending = this.tabs.filter((tab) => tab.kind === "terminal" && !tab.session_id);
      const pendingActive = pending.some((tab) => tab.id === this.activeTabId) ? this.activeTabId : "";
      try {
        const state = (await windowApi.GetState(this.windowId)) as WindowState;
        this.tabs = (state.tabs || []) as TabItem[];
        this.activeTabId = state.active_tab_id;
      } catch {
        const tab = newTab("vaults", i18n.global.t("tab.hosts"));
        this.tabs = [tab];
        this.activeTabId = tab.id;
      }
      // 主窗口补上主机标签；终端窗口保持后端给出的终端列表
      if (this.windowId === "main") {
        this.tabs = ensureHostsTab(this.tabs);
      } else {
        this.tabs = this.tabs.filter((tab) => tab.kind === "terminal" && tab.session_id);
      }
      pending.forEach((tab) => {
        if (this.windowId === "main" && !this.tabs.some((item) => item.id === tab.id)) {
          this.tabs.push(tab);
        }
      });
      if (pendingActive) {
        this.activeTabId = pendingActive;
      }
      if (!this.tabs.some((item) => item.id === this.activeTabId)) {
        this.activeTabId = this.tabs[0]?.id || "";
      }
      await this.persist();
    },
    /** 把当前标签写回后端。连接中的空会话不落盘，避免重启后留下断线标签。 */
    async persist() {
      const tabs = this.tabs.filter((tab) => !(tab.kind === "terminal" && !tab.session_id));
      const activeTabId = tabs.some((tab) => tab.id === this.activeTabId)
        ? this.activeTabId
        : tabs[0]?.id || this.activeTabId;
      await windowApi.SaveState({
        window_id: this.windowId,
        tabs,
        active_tab_id: activeTabId,
      });
    },
    /** 激活指定标签。 */
    async activate(tabId: string) {
      this.activeTabId = tabId;
      await this.persist();
    },
    /** 打开或聚焦某类功能标签。终端窗口不打开主机等工作台页面。 */
    async openKind(kind: string, title: string) {
      if (this.windowId !== "main" && kind !== "terminal") {
        return null;
      }
      const existing = this.tabs.find((item) => item.kind === kind && kind !== "terminal");
      if (existing) {
        await this.activate(existing.id);
        return existing;
      }
      const tab = newTab(kind, title);
      this.tabs.push(tab);
      this.activeTabId = tab.id;
      await this.persist();
      return tab;
    },
    /** 新增空白标签页。 */
    async openNewTab() {
      return this.openKind("newtab", i18n.global.t("tab.newTab"));
    },
    /** 打开终端标签。 */
    async openTerminal(payload: any) {
      const tab = newTab("terminal", payload.title, {
        session_id: payload.session_id,
        host_id: payload.host_id || "",
      });
      this.tabs.push(tab);
      this.activeTabId = tab.id;
      await this.persist();
      return tab;
    },
    /** 先插入连接中的终端标签，会话成功后再写入 session。 */
    openConnecting(payload: any) {
      const tab = newTab("terminal", payload.title, {
        host_id: payload.host_id || "",
      });
      tab.connecting = true;
      tab.connect_error = "";
      tab.connect_os_id = payload.os_id || "";
      tab.connect_address = payload.address || "";
      tab.connect_username = payload.username || "";
      tab.connect_port = Number(payload.port) || 0;
      this.tabs.push(tab);
      this.activeTabId = tab.id;
      return tab;
    },
    /** 连接成功后补上会话，并清掉加载态。 */
    async finishConnecting(tabId: string, payload: any) {
      const tab = this.tabs.find((item) => item.id === tabId);
      if (!tab) {
        return null;
      }
      tab.session_id = payload.session_id;
      tab.host_id = payload.host_id || tab.host_id;
      tab.title = payload.title || tab.title;
      tab.connecting = false;
      tab.connect_error = "";
      await this.persist();
      return tab;
    },
    /** 连接失败时留在当前标签展示错误，方便重试。 */
    failConnecting(tabId: string, message: string) {
      const tab = this.tabs.find((item) => item.id === tabId);
      if (!tab) {
        return;
      }
      tab.connecting = false;
      tab.connect_error = message;
    },
    /** 重试前重新进入加载态。 */
    markConnecting(tabId: string) {
      const tab = this.tabs.find((item) => item.id === tabId);
      if (!tab) {
        return;
      }
      tab.connecting = true;
      tab.connect_error = "";
      this.activeTabId = tab.id;
    },
    /** 关闭标签，必要时关闭对应会话。主机标签常驻，直接忽略。 */
    async closeTab(tabId: string, closeSession = true) {
      const index = this.tabs.findIndex((item) => item.id === tabId);
      if (index < 0) {
        return;
      }
      const tab = this.tabs[index];
      if (isPinnedTab(tab)) {
        return;
      }
      if (closeSession && tab.session_id) {
        await terminalApi.CloseSession(tab.session_id);
      }
      this.tabs.splice(index, 1);
      // 终端窗口关掉最后一个标签后直接关窗，不再回到主机页
      if (this.windowId !== "main" && !this.tabs.length) {
        await windowApi.ForceClose(this.windowId);
        return;
      }
      if (this.windowId === "main") {
        this.tabs = ensureHostsTab(this.tabs);
      }
      if (this.activeTabId === tabId) {
        this.activeTabId = this.tabs[Math.max(0, index - 1)]?.id || this.tabs[0]?.id || "";
      }
      await this.persist();
    },
    /** 关闭除指定标签外的其它标签。 */
    async closeOtherTabs(tabId: string) {
      // 1. 确认目标标签存在
      // 2. 关闭其余会话，主机标签始终保留
      // 3. 激活保留标签并写回窗口状态
      const keep = this.tabs.find((item) => item.id === tabId);
      if (!keep) {
        return;
      }
      const others = this.tabs.filter((item) => item.id !== tabId && !isPinnedTab(item));
      for (const tab of others) {
        if (tab.session_id) {
          await terminalApi.CloseSession(tab.session_id);
        }
      }
      if (this.windowId !== "main") {
        this.tabs = [keep];
        this.activeTabId = keep.id;
        await this.persist();
        return;
      }
      const pinned = this.tabs.find((item) => isPinnedTab(item));
      this.tabs = ensureHostsTab(isPinnedTab(keep) ? (pinned ? [pinned] : []) : pinned ? [pinned, keep] : [keep]);
      this.activeTabId = this.tabs.some((item) => item.id === keep.id) ? keep.id : this.tabs[0].id;
      await this.persist();
    },
    /** 关闭当前窗口全部标签，并回到主机页。 */
    async closeAllTabs() {
      // 1. 关闭仍存活的会话
      // 2. 只保留常驻的主机标签
      // 3. 写回窗口状态
      for (const tab of this.tabs) {
        if (tab.session_id) {
          await terminalApi.CloseSession(tab.session_id);
        }
      }
      if (this.windowId !== "main") {
        await windowApi.ForceClose(this.windowId);
        return;
      }
      this.tabs = ensureHostsTab([]);
      this.activeTabId = this.tabs[0].id;
      await this.persist();
    },
    showToast(message: string) {
      this.toast = message;
      window.setTimeout(() => {
        if (this.toast === message) {
          this.toast = "";
        }
      }, 2400);
    },
    /** 标记会话已断开，供终端页展示重连。 */
    markSessionClosed(sessionId: string) {
      if (!sessionId) {
        return;
      }
      this.closedSessions = { ...this.closedSessions, [sessionId]: true };
    },
    /** 替换标签绑定的会话 ID，用于断线重连。 */
    async replaceSession(tabId: string, sessionId: string) {
      const tab = this.tabs.find((item) => item.id === tabId);
      if (!tab) {
        return;
      }
      if (tab.session_id) {
        const next = { ...this.closedSessions };
        delete next[tab.session_id];
        this.closedSessions = next;
      }
      tab.session_id = sessionId;
      await this.persist();
    },
  },
});
