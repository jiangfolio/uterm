<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, onUnmounted, ref, watch } from "vue";
import { BotMessageSquare, FolderOpen, ScrollText, SquarePen, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";
import { getPref, setPref } from "@/services/prefs";
import { useTermUiStore } from "@/stores/termUi";

const AgentPanel = defineAsyncComponent(() => import("@/modules/agent/AgentPanel.vue"));
const SnippetPanel = defineAsyncComponent(() => import("@/modules/snippets/SnippetPanel.vue"));
const props = defineProps({
  sftpOpen: { type: Boolean, default: false },
});
const emit = defineEmits(["toggle-sftp"]);
const { t } = useI18n();
const termUi = useTermUiStore();
const panel = ref("");
const dockEl = ref<HTMLElement | null>(null);
const dockWidth = ref(380);
const resizing = ref(false);
let stopResize: (() => void) | null = null;
const title = computed(() => {
  if (panel.value === "snippets") {
    return t("rail.snippets");
  }
  if (panel.value === "agent") {
    return t("rail.agent");
  }
  return "";
});

/** 右侧停靠面板默认宽度。 */
function defaultWidth() {
  return 380;
}

/** 把停靠面板宽度限制在窗口仍能露出终端的范围内。 */
function clampWidth(width: number) {
  const max = Math.max(280, window.innerWidth - 96);
  return Math.min(max, Math.max(280, Math.round(width)));
}

/** 读取右侧停靠面板上次保存的宽度。 */
function readWidth() {
  const raw = Number(getPref("uterm.rail.agent.width"));
  if (!Number.isFinite(raw) || raw <= 0) {
    return defaultWidth();
  }
  return clampWidth(raw);
}

/** 把右侧停靠面板宽度写入本地。 */
function saveWidth() {
  void setPref("uterm.rail.agent.width", String(dockWidth.value));
}

watch(panel, (name) => {
  if (name) {
    dockWidth.value = readWidth();
  }
});

onMounted(() => {
  dockWidth.value = readWidth();
});

/** 切换右侧停靠面板；再点同一图标则关闭。 */
function toggle(name: string) {
  panel.value = panel.value === name ? "" : name;
}

/** 关闭当前右侧停靠面板。 */
function closePanel() {
  panel.value = "";
}

async function openSftp() {
  emit("toggle-sftp");
}

/** 开始拖动停靠面板左边缘改变宽度。 */
function startResize(event: PointerEvent) {
  // 1. 只响应左键，记录拖动态并捕获指针
  // 2. 用面板右边缘减去指针位置换算宽度
  // 3. 松开后写入本地，刷新后保持
  if (event.button !== 0 || !panel.value) {
    return;
  }
  event.preventDefault();
  event.stopPropagation();
  stopResize?.();
  resizing.value = true;
  const target = event.currentTarget as HTMLElement;
  target.setPointerCapture(event.pointerId);
  const onMove = (moveEvent: PointerEvent) => {
    const box = dockEl.value?.getBoundingClientRect();
    if (!box) {
      return;
    }
    dockWidth.value = clampWidth(box.right - moveEvent.clientX);
  };
  const onUp = () => {
    resizing.value = false;
    saveWidth();
    target.removeEventListener("pointermove", onMove);
    target.removeEventListener("pointerup", onUp);
    target.removeEventListener("pointercancel", onUp);
    stopResize = null;
  };
  stopResize = onUp;
  target.addEventListener("pointermove", onMove);
  target.addEventListener("pointerup", onUp);
  target.addEventListener("pointercancel", onUp);
}

/** 双击左边缘恢复停靠面板默认宽度。 */
function resetWidth() {
  if (!panel.value) {
    return;
  }
  dockWidth.value = defaultWidth();
  saveWidth();
}

onUnmounted(() => {
  stopResize?.();
});
</script>

<template>
  <div class="right-rail" :class="{ resizing }">
    <!-- 脚本与 Agent 与 SFTP 一样占真实分栏，不再盖在终端上 -->
    <aside
      v-show="panel"
      ref="dockEl"
      class="dock"
      :style="{ width: `${dockWidth}px` }"
    >
      <div
        class="resize"
        role="separator"
        aria-orientation="vertical"
        :title="t('rail.resizeHint')"
        @pointerdown="startResize"
        @dblclick="resetWidth"
      />
      <header v-if="panel !== 'agent'">
        <strong>{{ title }}</strong>
        <button class="close-btn" type="button" :title="t('tab.close')" @click="closePanel">
          <UiIcon :icon="X" :size="14" />
        </button>
      </header>
      <SnippetPanel v-if="panel === 'snippets'" />
      <AgentPanel v-show="panel === 'agent'" @close="closePanel" />
    </aside>
    <aside class="rail">
      <button
        class="rail-btn"
        :class="{ active: panel === 'snippets' }"
        type="button"
        :title="t('rail.snippets')"
        @click="toggle('snippets')"
      >
        <UiIcon :icon="ScrollText" :size="16" />
      </button>
      <button
        class="rail-btn"
        :class="{ active: panel === 'agent' }"
        type="button"
        :title="t('rail.agent')"
        @click="toggle('agent')"
      >
        <UiIcon :icon="BotMessageSquare" :size="16" />
      </button>
      <button
        class="rail-btn"
        :class="{ active: props.sftpOpen }"
        type="button"
        :title="t('rail.sftp')"
        @click="openSftp"
      >
        <UiIcon :icon="FolderOpen" :size="16" />
      </button>
      <button
        class="rail-btn"
        :class="{ active: termUi.cmdBarOpen }"
        type="button"
        :title="t('rail.command')"
        @click="termUi.toggleCmdBar()"
      >
        <UiIcon :icon="SquarePen" :size="16" />
      </button>
    </aside>
  </div>
</template>

<style scoped lang="scss">
.right-rail {
  position: relative;
  display: flex;
  flex-shrink: 0;
  height: 100%;
}
.right-rail.resizing {
  cursor: col-resize;
  user-select: none;
}
.dock {
  position: relative;
  flex-shrink: 0;
  height: 100%;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  background: var(--bg-elevated);
  border-left: 1px solid var(--border);
}
.dock > :deep(.panel) {
  flex: 1;
  min-height: 0;
  height: auto;
}
.resize {
  position: absolute;
  top: 0;
  left: 0;
  bottom: 0;
  width: 1px;
  cursor: col-resize;
  touch-action: none;
  background: transparent;
  z-index: 1;
}
.resize::after {
  content: "";
  position: absolute;
  inset: 0 -5px;
}
.resize:hover,
.right-rail.resizing .resize {
  background: var(--accent);
}
.dock header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.dock header strong {
  font-size: 13px;
}
.close-btn {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.close-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.dock :deep(.panel) {
  flex: 1;
  min-width: 0;
  min-height: 0;
}
.rail {
  width: $right-rail-width;
  flex-shrink: 0;
  background: var(--rail);
  color: var(--rail-text);
  border-left: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  padding: 8px 0;
}
.rail-btn {
  width: 32px;
  height: 32px;
  border: 0;
  border-radius: 10px;
  background: transparent;
  color: var(--rail-muted);
  display: grid;
  place-items: center;
}
.rail-btn:hover {
  background: var(--rail-hover);
  color: var(--rail-text);
}
.rail-btn:active {
  background: var(--rail-press);
}
.rail-btn.active {
  background: var(--bg-active);
  color: var(--text);
}
</style>
