<script setup lang="ts">
import { computed, ref } from "vue";
import { Plus, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import ContextMenu from "@/components/ContextMenu.vue";
import UiIcon from "@/components/UiIcon.vue";
import { windowApi } from "@/services/api";
import { useWindowStore } from "@/stores/window";

const win = useWindowStore();
const { t } = useI18n();
const tearing = ref<{ tab: any; x: number; y: number } | null>(null);
const menu = ref<any>(null);

async function detachTab(tab: any) {
  if (!tab || tab.kind !== "terminal" || !tab.session_id) {
    return;
  }
  try {
    // 1. 后端把标签拆到新窗口并迁移会话
    await windowApi.DetachTab(win.windowId, tab.id);
    // 2. 原窗口按后端状态刷新，避免本地列表和会话归属不一致
    await win.bootstrap();
  } catch (err: any) {
    win.showToast(err?.message || t("nav.detachFailed"));
  }
}

function onTabPointerDown(event: PointerEvent, tab: any) {
  if (event.button !== 0) {
    return;
  }
  const target = event.target as HTMLElement | null;
  if (target?.closest("i")) {
    return;
  }
  tearing.value = { tab, x: event.screenX, y: event.screenY };
  (event.currentTarget as HTMLElement).setPointerCapture(event.pointerId);
}

function clearTear() {
  tearing.value = null;
}

async function onTabPointerUp(event: PointerEvent, tab: any) {
  const state = tearing.value;
  tearing.value = null;
  if (!state || state.tab.id !== tab.id) {
    return;
  }
  // 1. 位移太小视为点击，只激活标签
  const moved = Math.hypot(event.screenX - state.x, event.screenY - state.y);
  if (moved < 32) {
    return;
  }
  // 2. 拖出窗口，或从标签栏向下拖出，视为拆到新窗口
  const outsideWindow =
    event.clientX < 0 ||
    event.clientY < 0 ||
    event.clientX > window.innerWidth ||
    event.clientY > window.innerHeight;
  const tornDown = event.clientY > 108;
  if (outsideWindow || tornDown) {
    await detachTab(tab);
  }
}

function tabTitle(tab: any) {
  if (tab.kind === "vaults") return t("tab.hosts");
  if (tab.kind === "sftp") return t("tab.sftp");
  if (tab.kind === "snippets") return t("tab.snippets");
  if (tab.kind === "monitor") return t("tab.monitor");
  if (tab.kind === "docker") return t("tab.docker");
  if (tab.kind === "settings") return t("tab.settings");
  if (tab.kind === "about") return t("tab.about");
  if (tab.kind === "newtab") return t("tab.newTab");
  return tab.title;
}

function openTabMenu(event: MouseEvent, tab: any) {
  menu.value = { x: event.clientX, y: event.clientY, tab };
}

const menuItems = computed(() => {
  const tab = menu.value?.tab;
  const items: any[] = [];
  if (tab?.kind !== "vaults") {
    items.push({ id: "close", label: t("tab.close") });
  }
  items.push({ id: "closeOthers", label: t("tab.closeOthers") });
  items.push({ id: "closeAll", label: t("tab.closeAll") });
  if (tab?.kind !== "vaults" && tab?.session_id) {
    items.push({ id: "detach", label: t("tab.detach") });
  }
  return items;
});

async function onTabMenu(action: string) {
  // 1. 取出当前标签后关闭菜单
  // 2. 按动作关闭、关闭其它、全部关闭或拆到新窗口
  const tab = menu.value?.tab;
  menu.value = null;
  if (!tab) {
    return;
  }
  if (action === "close") {
    await win.closeTab(tab.id);
  } else if (action === "closeOthers") {
    await win.closeOtherTabs(tab.id);
  } else if (action === "closeAll") {
    await win.closeAllTabs();
  } else if (action === "detach") {
    await detachTab(tab);
  }
}
</script>

<template>
  <div class="tabbar">
    <div class="tabs">
      <button
        v-for="tab in win.tabs"
        :key="tab.id"
        class="tab"
        :class="{ active: tab.id === win.activeTabId }"
        type="button"
        @click="win.activate(tab.id)"
        @pointerdown="onTabPointerDown($event, tab)"
        @pointerup="onTabPointerUp($event, tab)"
        @pointercancel="clearTear"
        @contextmenu.prevent="openTabMenu($event, tab)"
      >
        <span>{{ tabTitle(tab) }}</span>
        <i v-if="tab.kind !== 'vaults'" @click.stop="win.closeTab(tab.id)"><UiIcon :icon="X" :size="12" /></i>
      </button>
    </div>
    <button v-if="win.workspace" class="plus" type="button" :title="t('tab.newTab')" @click="win.openNewTab()">
      <UiIcon :icon="Plus" :size="14" />
    </button>
    <ContextMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems"
      @close="menu = null"
      @select="onTabMenu"
    />
  </div>
</template>

<style scoped lang="scss">
.tabbar {
  height: $tabbar-height;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 0 8px;
  background: var(--bg);
  border-bottom: 0;
  user-select: none;
}
.tabs {
  flex: 0 1 auto;
  display: flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  overflow-x: auto;
  overflow-y: hidden;
}
.tabs::-webkit-scrollbar {
  height: 0;
}
.tab,
.plus {
  --wails-draggable: no-drag;
  border: 0;
  background: transparent;
}
.tab {
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: 180px;
  flex: 0 0 auto;
  padding: 6px 10px;
  border-radius: 10px;
  color: var(--text-muted);
  touch-action: none;
}
.plus {
  width: 28px;
  height: 28px;
  flex-shrink: 0;
  border-radius: $radius-sm;
  display: grid;
  place-items: center;
  color: var(--text-muted);
}
.tab:hover,
.plus:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.tab:active,
.plus:active {
  background: var(--bg-press);
}
.tab.active {
  background: var(--bg-elevated);
  color: var(--text);
}
.tab span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tab i {
  width: 18px;
  height: 18px;
  display: grid;
  place-items: center;
  border-radius: 4px;
  flex-shrink: 0;
}
.tab i:hover {
  background: var(--bg-muted);
}
</style>
