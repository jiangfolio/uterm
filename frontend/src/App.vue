<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted } from "vue";
import { Events } from "@wailsio/runtime";
import { useShortcuts } from "@/composables/useShortcuts";
import { connectTerminalStream } from "@/services/terminalStream";
import { confirmDialog } from "@/services/dialog";
import { windowApi } from "@/services/api";
import { revealCurrentWindow } from "@/services/panel";
import { useHostsStore } from "@/stores/hosts";
import { useSettingsStore } from "@/stores/settings";
import { useUpdateStore } from "@/stores/update";
import { loadPrefs } from "@/services/prefs";
import { i18n } from "@/i18n";
import { useTermUiStore } from "@/stores/termUi";
import { useWindowStore } from "@/stores/window";

const AppShell = defineAsyncComponent(() => import("@/layouts/AppShell.vue"));
const SettingsView = defineAsyncComponent(() => import("@/modules/settings/SettingsView.vue"));
const AboutView = defineAsyncComponent(() => import("@/modules/about/AboutView.vue"));
const DialogView = defineAsyncComponent(() => import("@/modules/dialog/DialogView.vue"));
const SftpView = defineAsyncComponent(() => import("@/modules/sftp/SftpView.vue"));
const TransferCenter = defineAsyncComponent(() => import("@/modules/sftp/TransferCenter.vue"));
const HostPicker = defineAsyncComponent(() => import("@/modules/hosts/HostPicker.vue"));
const HostEditorDialog = defineAsyncComponent(() => import("@/modules/hosts/HostEditorDialog.vue"));
const SnippetEditorDialog = defineAsyncComponent(() => import("@/modules/snippets/SnippetEditorDialog.vue"));
const AppDialog = defineAsyncComponent(() => import("@/modules/dialog/AppDialog.vue"));

const win = useWindowStore();
const hosts = useHostsStore();
const settings = useSettingsStore();
const update = useUpdateStore();
const termUi = useTermUiStore();
const panel = computed(() => new URLSearchParams(window.location.search).get("panel") || "");
const isWorkspace = computed(
  () => panel.value !== "settings" && panel.value !== "about" && panel.value !== "dialog" && panel.value !== "sftp",
);
useShortcuts();

const offs: Array<() => void> = [];

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

/** 主窗口空闲后预取其它窗口页面，缩短下次打开时间。 */
function prefetchPanels() {
  void import("@/modules/dialog/DialogView.vue");
  void import("@/modules/settings/SettingsView.vue");
  void import("@/modules/about/AboutView.vue");
  void import("@/modules/sftp/SftpView.vue");
  void import("@/modules/hosts/HostEditor.vue");
  void import("@/modules/hosts/HostEditorDialog.vue");
  void import("@/modules/sftp/FileEditor.vue");
  void import("@/modules/snippets/SnippetEditor.vue");
  void import("@/modules/snippets/SnippetEditorDialog.vue");
}

onMounted(async () => {
  if (!isWorkspace.value) {
    return;
  }
  // 1. 窗口就绪后再迁一次本地残留偏好，避免启动过早读不到 WebView 存储
  // 2. 初始化窗口、设置和主机数据
  // 3. 连接终端流并显示主窗口
  // 4. 监听跨窗口事件，预取辅助窗口，并后台检查 GitHub 新版本
  await loadPrefs(true);
  termUi.hydrate();
  await Promise.all([win.bootstrap(), settings.load(), hosts.load(), import("@/layouts/AppShell.vue")]);
  connectTerminalStream();
  await nextTick();
  await revealCurrentWindow();
  prefetchPanels();
  void (async () => {
    await update.loadVersion();
    await update.check();
    await nextTick();
    await update.promptIfNeeded();
  })();
  offs.push(Events.On("hosts:changed", () => hosts.load()));
  offs.push(Events.On("settings:changed", () => settings.load()));
  offs.push(Events.On("window:changed", () => win.bootstrap()));
  offs.push(
    Events.On("window:close-request", async (ev: any) => {
      // 1. 只处理当前窗口的关闭确认
      // 2. 用户确认后再强制关闭，避免系统关闭被再次拦住
      const windowId = String(eventData(ev) || "");
      if (windowId !== win.windowId) {
        return;
      }
      if (await confirmDialog(i18n.global.t("window.close"), i18n.global.t("window.closeConfirm"), true)) {
        await windowApi.ForceClose(win.windowId);
      }
    }),
  );
  offs.push(
    Events.On("session:closed", async (ev: any) => {
      const data = eventData(ev) || {};
      const sessionId = data.session_id;
      win.markSessionClosed(sessionId);
      const tab = win.tabs.find((item) => item.session_id === sessionId);
      if (tab) {
        win.showToast(i18n.global.t("terminal.closed", { title: tab.title }));
      }
    }),
  );
});

onUnmounted(() => {
  offs.forEach((off) => off());
});
</script>

<template>
  <SettingsView v-if="panel === 'settings'" />
  <AboutView v-else-if="panel === 'about'" />
  <DialogView v-else-if="panel === 'dialog'" />
  <div v-else-if="panel === 'sftp'" class="sftp-panel">
    <SftpView />
    <TransferCenter />
    <HostPicker />
    <div v-if="win.toast" class="toast">{{ win.toast }}</div>
  </div>
  <template v-else>
    <AppShell />
    <HostPicker />
    <HostEditorDialog />
    <SnippetEditorDialog />
  </template>
  <AppDialog />
</template>

<style scoped lang="scss">
.sftp-panel {
  width: 100%;
  height: 100%;
  min-width: 0;
  overflow: hidden;
  position: relative;
}
.toast {
  position: absolute;
  top: 16px;
  left: 50%;
  transform: translateX(-50%);
  max-width: min(420px, calc(100% - 32px));
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  padding: 8px 12px;
  border-radius: $radius-sm;
  box-shadow: var(--shadow);
}
</style>
