<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { WebLinksAddon } from "@xterm/addon-web-links";
import "@xterm/xterm/css/xterm.css";
import { RotateCcw } from "@lucide/vue";
import ContextMenu from "@/components/ContextMenu.vue";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import { readClipboard, writeClipboard } from "@/services/clipboard";
import {
  attachSession,
  onTerminalData,
  resizeTerminal,
  sendTerminalInput,
} from "@/services/terminalStream";
import { terminalApi } from "@/services/api";
import { translateError } from "@/services/errors";
import { useI18n } from "vue-i18n";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";
import CommandBar from "./CommandBar.vue";
import { useTermUiStore } from "@/stores/termUi";
import { terminalTheme } from "./theme";

const props = defineProps({
  tab: { type: Object, required: true },
});

const hostEl = ref<HTMLElement | null>(null);
const settings = useSettingsStore();
const termUi = useTermUiStore();
const win = useWindowStore();
const { t } = useI18n();
const reconnecting = ref(false);
const menu = ref<any>(null);
let term: Terminal | null = null;
let fit: FitAddon | null = null;
let offData: (() => void) | null = null;
let resizeObserver: ResizeObserver | null = null;

const disconnected = computed(() => Boolean(win.closedSessions[props.tab.session_id]));

/** 当前终端是否处于可见且已完成布局的状态。 */
function isTerminalVisible() {
  const el = hostEl.value;
  if (!el || win.activeTabId !== props.tab.id) {
    return false;
  }
  return el.clientWidth >= 16 && el.clientHeight >= 16;
}

/** 按可视区域重算行列，并通知会话同步尺寸。 */
function fitAndResize() {
  // 1. 隐藏或尚未布局完成时跳过，避免按 0 尺寸或错误宽度改列数
  // 2. 按容器可视宽高拟合 xterm
  // 3. 清掉横向滚动，防止长命令被卷出左侧
  // 4. 把新的列数行数发给后端 PTY
  if (!fit || !term || !props.tab.session_id || !isTerminalVisible()) {
    return;
  }
  fit.fit();
  const wrap = hostEl.value?.parentElement;
  if (hostEl.value) {
    hostEl.value.scrollLeft = 0;
    hostEl.value.scrollTop = 0;
  }
  if (wrap) {
    wrap.scrollLeft = 0;
    wrap.scrollTop = 0;
  }
  resizeTerminal(props.tab.session_id, term.cols, term.rows);
}

/** 等右侧栏和标签切换完成布局后再拟合，避免仍按旧宽度计算。 */
function scheduleFit() {
  void nextTick(() => {
    requestAnimationFrame(() => fitAndResize());
  });
}

async function reconnect() {
  reconnecting.value = true;
  try {
    const opened = await terminalApi.Reconnect(
      props.tab.session_id,
      props.tab.host_id || "",
      win.windowId,
      term?.cols || 80,
      term?.rows || 24,
    );
    await win.replaceSession(props.tab.id, opened.session_id);
    term?.reset();
    attachSession(opened.session_id);
    scheduleFit();
  } catch (err: any) {
    win.showToast(translateError(err?.message || "", t("terminal.reconnectFailed")));
  } finally {
    reconnecting.value = false;
  }
}

onMounted(() => {
  // 1. 创建 xterm 并挂到容器
  // 2. 订阅会话输出并 attach 到当前窗口
  // 3. 把键盘输入写回终端流
  term = new Terminal({
    convertEol: true,
    cursorBlink: true,
    drawBoldTextInBrightColors: true,
    minimumContrastRatio: 1,
    fontSize: Number(settings.values.terminal_font_size) || 13,
    fontFamily: settings.values.terminal_font,
    theme: terminalTheme,
  });
  fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon());
  if (hostEl.value) {
    term.open(hostEl.value);
  }
  scheduleFit();
  // 拦截复制粘贴组合键，避免 Ctrl+C 在有选区时被当成中断
  term.attachCustomKeyEventHandler((event) => handleClipboardKey(event));
  term.onData((data) => {
    if (!disconnected.value) {
      sendTerminalInput(props.tab.session_id, data);
    }
  });
  offData = onTerminalData((sessionId, payload) => {
    if (sessionId === props.tab.session_id) {
      term?.write(payload);
    }
  });
  attachSession(props.tab.session_id);
  resizeObserver = new ResizeObserver(() => scheduleFit());
  if (hostEl.value) {
    resizeObserver.observe(hostEl.value);
    hostEl.value.addEventListener("wheel", onWheelZoom, { passive: false });
  }
});

async function copySelection() {
  const text = term?.getSelection() || "";
  if (!text) {
    return;
  }
  try {
    await writeClipboard(text);
  } catch (err: any) {
    win.showToast(err?.message || t("terminal.copyFailed"));
  }
}

async function pasteClipboard() {
  if (disconnected.value) {
    return;
  }
  try {
    const text = await readClipboard();
    if (text) {
      term?.paste(text);
    }
  } catch (err: any) {
    win.showToast(err?.message || t("terminal.pasteFailed"));
  }
}

/** 拦截复制粘贴快捷键，避免被送进远端会话。 */
function handleClipboardKey(event: KeyboardEvent) {
  if (event.type !== "keydown") {
    return true;
  }
  const key = event.key.toLowerCase();
  const ctrl = event.ctrlKey || event.metaKey;
  if (!ctrl) {
    return true;
  }
  // 1. 有选区时 Ctrl+C 复制；无选区则交给终端发送中断
  // 2. Ctrl+Shift+C / Cmd+C 复制
  // 3. Ctrl+Shift+V / Cmd+V 粘贴
  if (key === "c" && (event.shiftKey || event.metaKey || Boolean(term?.hasSelection()))) {
    event.preventDefault();
    void copySelection();
    return false;
  }
  if (key === "v" && (event.shiftKey || event.metaKey)) {
    event.preventDefault();
    void pasteClipboard();
    return false;
  }
  return true;
}

function openTermMenu(event: MouseEvent) {
  event.preventDefault();
  menu.value = { x: event.clientX, y: event.clientY };
}

async function onTermMenu(action: string) {
  menu.value = null;
  if (action === "copy") {
    await copySelection();
  } else if (action === "paste") {
    await pasteClipboard();
  }
}

function onWheelZoom(event: WheelEvent) {
  if (!event.ctrlKey && !event.metaKey) {
    return;
  }
  event.preventDefault();
  void settings.bumpFontSize(event.deltaY < 0 ? 1 : -1);
}

watch(
  () => win.activeTabId,
  () => {
    if (win.activeTabId === props.tab.id) {
      scheduleFit();
    }
  },
  { flush: "post" },
);

watch(
  () => termUi.cmdBarOpen,
  () => {
    scheduleFit();
  },
);

watch(
  () => [settings.values.terminal_font_size, settings.values.terminal_font],
  () => {
    if (!term) {
      return;
    }
    term.options.fontSize = Number(settings.values.terminal_font_size) || 13;
    term.options.fontFamily = settings.values.terminal_font;
    scheduleFit();
  },
);

onBeforeUnmount(() => {
  offData?.();
  resizeObserver?.disconnect();
  hostEl.value?.removeEventListener("wheel", onWheelZoom);
  term?.dispose();
});
</script>

<template>
  <div class="terminal-wrap" @contextmenu="openTermMenu">
    <div ref="hostEl" class="terminal-host" />
    <CommandBar v-if="termUi.cmdBarOpen" :session-id="tab.session_id" :disabled="disconnected" />
    <ContextMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :items="[
        { id: 'copy', label: t('terminal.copy') },
        { id: 'paste', label: t('terminal.paste') },
      ]"
      @close="menu = null"
      @select="onTermMenu"
    />
    <!-- 断开会话：文案和重连按钮在终端区域内水平垂直居中 -->
    <div v-if="disconnected" class="overlay">
      <p>{{ t("terminal.disconnected") }}</p>
      <UiButton
        variant="primary"
        icon
        :disabled="reconnecting"
        :title="reconnecting ? t('terminal.reconnecting') : t('terminal.reconnect')"
        @click="reconnect"
      >
        <UiIcon :icon="RotateCcw" :size="16" />
      </UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.terminal-wrap,
.terminal-host {
  width: 100%;
  height: 100%;
  min-width: 0;
  background: var(--terminal-bg);
}
.terminal-wrap {
  position: relative;
  display: flex;
  flex-direction: column;
  padding: 8px 8px 0;
  overflow: hidden;
}
.terminal-host {
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
.terminal-host :deep(.xterm) {
  max-width: 100%;
}
.terminal-host :deep(.xterm),
.terminal-host :deep(.xterm *) {
  user-select: text;
  -webkit-user-select: text;
}
.terminal-host :deep(.xterm-viewport),
.terminal-host :deep(.xterm-screen) {
  background: var(--terminal-bg);
}
.terminal-host :deep(.xterm-viewport) {
  scrollbar-width: thin;
  scrollbar-color: rgba(230, 237, 243, 0.28) transparent;
}
.terminal-host :deep(.xterm-viewport)::-webkit-scrollbar {
  width: 6px;
  height: 6px;
}
.terminal-host :deep(.xterm-viewport)::-webkit-scrollbar-thumb {
  background: rgba(230, 237, 243, 0.28);
  border-radius: 999px;
}
.terminal-host :deep(.xterm-viewport)::-webkit-scrollbar-thumb:hover {
  background: rgba(230, 237, 243, 0.46);
}
.terminal-host :deep(.xterm-viewport)::-webkit-scrollbar-track {
  background: transparent;
}
.overlay {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  background: rgba(8, 10, 14, 0.62);
  color: #fff;
  text-align: center;
}
.overlay p {
  margin: 0;
}
</style>
