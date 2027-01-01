<script setup lang="ts">
import { computed, defineAsyncComponent, ref } from "vue";
import SideRail from "./SideRail.vue";
import RightRail from "./RightRail.vue";
import TabBar from "./TabBar.vue";
import HostsView from "@/modules/hosts/HostsView.vue";
import ConnectingView from "@/modules/terminal/ConnectingView.vue";

const SftpView = defineAsyncComponent(() => import("@/modules/sftp/SftpView.vue"));
const TerminalView = defineAsyncComponent(() => import("@/modules/terminal/TerminalView.vue"));
const NewTabView = defineAsyncComponent(() => import("@/modules/newtab/NewTabView.vue"));
const SnippetsView = defineAsyncComponent(() => import("@/modules/snippets/SnippetsView.vue"));
const MonitorView = defineAsyncComponent(() => import("@/modules/monitor/MonitorView.vue"));
const DockerView = defineAsyncComponent(() => import("@/modules/docker/DockerView.vue"));
const SettingsView = defineAsyncComponent(() => import("@/modules/settings/SettingsView.vue"));
const AboutView = defineAsyncComponent(() => import("@/modules/about/AboutView.vue"));
import TransferCenter from "@/modules/sftp/TransferCenter.vue";
import { useI18n } from "vue-i18n";
import { useTransferStore } from "@/stores/transfer";
import { useWindowStore } from "@/stores/window";
import { getPref, setPref } from "@/services/prefs";

const win = useWindowStore();
const transfer = useTransferStore();
const { t } = useI18n();
transfer.listen();
const contentEl = ref<HTMLElement | null>(null);
const sftpDock = ref(false);
const dockHeight = ref(readDockHeight());
const docking = ref(false);
let stopDock: (() => void) | null = null;

const isTerminal = computed(() => win.activeTab?.kind === "terminal" && Boolean(win.activeTab?.session_id));
const connectingTab = computed(() => {
  const tab = win.activeTab;
  if (tab?.kind === "terminal" && !tab.session_id) {
    return tab;
  }
  return null;
});
const dockHostId = computed(() => String(win.activeTab?.host_id || ""));
const showDock = computed(() => sftpDock.value && isTerminal.value);

/** 读取终端底栏上次高度。 */
function readDockHeight() {
  const raw = Number(getPref("uterm.term.sftp.height"));
  if (!Number.isFinite(raw) || raw < 160) {
    return 280;
  }
  return raw;
}

/** 把底栏高度限制在终端仍可用的范围内。 */
function clampDockHeight(height: number) {
  const box = contentEl.value?.getBoundingClientRect();
  const max = box ? Math.max(160, box.height - 128) : height;
  return Math.min(max, Math.max(160, Math.round(height)));
}

function toggleSftpDock() {
  sftpDock.value = !sftpDock.value;
  if (sftpDock.value) {
    dockHeight.value = clampDockHeight(dockHeight.value);
  }
}

/** 关闭终端底栏的传输面板。 */
function closeSftpDock() {
  sftpDock.value = false;
}

/** 开始拖动终端与 SFTP 的上下分栏。 */
function startDockSplit(event: PointerEvent) {
  // 1. 只响应左键，记录拖动态并捕获指针
  // 2. 按指针到内容区底部的距离换算底栏高度
  // 3. 松开后写入本地，刷新后保持
  if (event.button !== 0) {
    return;
  }
  event.preventDefault();
  stopDock?.();
  docking.value = true;
  const target = event.currentTarget as HTMLElement;
  target.setPointerCapture(event.pointerId);
  const onMove = (moveEvent: PointerEvent) => {
    const box = contentEl.value?.getBoundingClientRect();
    if (!box || box.height <= 0) {
      return;
    }
    dockHeight.value = clampDockHeight(box.bottom - moveEvent.clientY);
  };
  const onUp = () => {
    docking.value = false;
    void setPref("uterm.term.sftp.height", String(dockHeight.value));
    target.removeEventListener("pointermove", onMove);
    target.removeEventListener("pointerup", onUp);
    target.removeEventListener("pointercancel", onUp);
    stopDock = null;
  };
  stopDock = onUp;
  target.addEventListener("pointermove", onMove);
  target.addEventListener("pointerup", onUp);
  target.addEventListener("pointercancel", onUp);
}

/** 双击分隔条恢复默认底栏高度。 */
function resetDockSplit() {
  dockHeight.value = clampDockHeight(280);
  void setPref("uterm.term.sftp.height", String(dockHeight.value));
}
</script>

<template>
  <div class="shell">
    <div class="body">
      <SideRail v-if="win.workspace" />
      <div class="workspace">
        <TabBar />
        <main
          ref="contentEl"
          class="content"
          :class="{ docking }"
        >
          <div class="stage">
            <HostsView v-if="win.activeTab?.kind === 'vaults'" />
            <SftpView v-else-if="win.activeTab?.kind === 'sftp'" />
            <SnippetsView v-else-if="win.activeTab?.kind === 'snippets'" />
            <MonitorView v-else-if="win.activeTab?.kind === 'monitor'" />
            <DockerView v-else-if="win.activeTab?.kind === 'docker'" />
            <SettingsView v-else-if="win.activeTab?.kind === 'settings'" />
            <AboutView v-else-if="win.activeTab?.kind === 'about'" />
            <NewTabView v-else-if="win.activeTab?.kind === 'newtab'" />
            <ConnectingView v-if="connectingTab" :tab="connectingTab" />
            <TerminalView
              v-for="tab in win.tabs.filter((item) => item.kind === 'terminal' && item.session_id)"
              v-show="win.activeTabId === tab.id"
              :key="tab.id"
              :tab="tab"
            />
          </div>
          <!-- 终端底栏：SFTP 与终端上下分栏，分隔条可拖动 -->
          <template v-if="showDock">
            <div
              class="dock-split"
              role="separator"
              aria-orientation="horizontal"
              :title="t('sftp.dockSplitHint')"
              @pointerdown="startDockSplit"
              @dblclick="resetDockSplit"
            />
            <div class="dock" :style="{ height: `${dockHeight}px` }">
              <SftpView :host-id="dockHostId" closable @close="closeSftpDock" />
            </div>
          </template>
        </main>
      </div>
      <!-- 右侧工具栏只在当前是终端标签时显示；脚本、Agent、SFTP 都走分栏而不是悬浮层 -->
      <RightRail v-if="isTerminal" :sftp-open="sftpDock" @toggle-sftp="toggleSftpDock" />
    </div>
    <div v-if="win.toast" class="toast">{{ win.toast }}</div>
    <TransferCenter />
  </div>
</template>

<style scoped lang="scss">
.shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
  position: relative;
}
.body {
  flex: 1;
  min-height: 0;
  display: flex;
}
.workspace {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.content.docking {
  cursor: row-resize;
  user-select: none;
}
.stage {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.dock-split {
  flex-shrink: 0;
  height: 1px;
  cursor: row-resize;
  touch-action: none;
  background: var(--border);
  position: relative;
}
.dock-split::after {
  content: "";
  position: absolute;
  inset: -4px 0;
}
.dock-split:hover,
.content.docking .dock-split {
  background: var(--accent);
}
.dock {
  flex-shrink: 0;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: var(--bg);
}
.toast {
  position: absolute;
  top: 16px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 40;
  max-width: min(420px, calc(100% - 32px));
  background: var(--bg-elevated);
  border: 1px solid var(--border);
  padding: 8px 12px;
  border-radius: $radius-sm;
  box-shadow: var(--shadow);
}
</style>
