<script setup lang="ts">
import { computed, onMounted, onUnmounted } from "vue";
import { Events } from "@wailsio/runtime";
import AppShell from "@/layouts/AppShell.vue";
import SettingsView from "@/modules/settings/SettingsView.vue";
import AboutView from "@/modules/about/AboutView.vue";
import DialogView from "@/modules/dialog/DialogView.vue";
import SftpView from "@/modules/sftp/SftpView.vue";
import { useShortcuts } from "@/composables/useShortcuts";
import { connectTerminalStream } from "@/services/terminalStream";
import { confirmDialog } from "@/services/dialog";
import { windowApi } from "@/services/api";
import { useHostsStore } from "@/stores/hosts";
import { useSettingsStore } from "@/stores/settings";
import { i18n } from "@/i18n";
import { useWindowStore } from "@/stores/window";

const win = useWindowStore();
const hosts = useHostsStore();
const settings = useSettingsStore();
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

onMounted(async () => {
  if (panel.value === "sftp") {
    // 独立 SFTP 窗口只需要设置、主机和面板窗口信息
    await Promise.all([win.bootstrapPanel(), settings.load(), hosts.load()]);
    return;
  }
  if (!isWorkspace.value) {
    return;
  }
  // 1. 初始化窗口、设置和主机数据
  // 2. 连接终端流
  // 3. 监听跨窗口事件
  await Promise.all([win.bootstrap(), settings.load(), hosts.load()]);
  connectTerminalStream();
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
    <div v-if="win.toast" class="toast">{{ win.toast }}</div>
  </div>
  <AppShell v-else />
</template>

<style scoped lang="scss">
.sftp-panel {
  height: 100%;
  position: relative;
}
.toast {
  position: absolute;
  right: 16px;
  bottom: 16px;
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  padding: 8px 12px;
  border-radius: $radius-sm;
  box-shadow: var(--shadow);
}
</style>
