<script setup lang="ts">
import { FolderOpen, Info, Monitor, ScrollText, Server, Settings } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";
import { terminalApi } from "@/services/api";
import { openAboutWindow, openSettingsWindow } from "@/services/dialog";
import { useWindowStore } from "@/stores/window";

const win = useWindowStore();
const { t } = useI18n();

async function openLocal() {
  try {
    const opened = await terminalApi.OpenLocal(win.windowId, 80, 24);
    await win.openTerminal(opened);
  } catch (err: any) {
    win.showToast(err?.message || t("terminal.localFailed"));
  }
}
</script>

<template>
  <aside class="rail">
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'vaults' }"
      type="button"
      :title="t('nav.hosts')"
      @click="win.openKind('vaults', t('tab.hosts'))"
    >
      <UiIcon :icon="Server" :size="16" />
    </button>
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'sftp' }"
      type="button"
      :title="t('nav.sftp')"
      @click="win.openKind('sftp', t('tab.sftp'))"
    >
      <UiIcon :icon="FolderOpen" :size="16" />
    </button>
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'snippets' }"
      type="button"
      :title="t('nav.snippets')"
      @click="win.openKind('snippets', t('tab.snippets'))"
    >
      <UiIcon :icon="ScrollText" :size="16" />
    </button>
    <button class="rail-btn" type="button" :title="t('nav.local')" @click="openLocal">
      <UiIcon :icon="Monitor" :size="16" />
    </button>
    <div class="spacer" />
    <button class="rail-btn" type="button" :title="t('nav.settings')" @click="openSettingsWindow">
      <UiIcon :icon="Settings" :size="16" />
    </button>
    <button class="rail-btn" type="button" :title="t('nav.about')" @click="openAboutWindow">
      <UiIcon :icon="Info" :size="16" />
    </button>
  </aside>
</template>

<style scoped lang="scss">
.rail {
  width: $rail-width;
  flex-shrink: 0;
  background: var(--rail);
  color: var(--rail-text);
  border-right: 1px solid var(--border);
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
  border-radius: 8px;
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
  background: var(--accent);
  color: var(--accent-text);
}
.spacer {
  flex: 1;
}
</style>
