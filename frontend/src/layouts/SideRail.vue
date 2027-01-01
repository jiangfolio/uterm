<script setup lang="ts">
import { Activity, Container, FolderOpen, Info, Monitor, ScrollText, Server, Settings } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";
import { connectLocal } from "@/services/connect";
import { openAboutWindow, openSettingsWindow } from "@/services/dialog";
import { useUpdateStore } from "@/stores/update";
import { useWindowStore } from "@/stores/window";

const win = useWindowStore();
const update = useUpdateStore();
const { t } = useI18n();

async function openLocal() {
  await connectLocal();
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
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'monitor' }"
      type="button"
      :title="t('nav.monitor')"
      @click="win.openKind('monitor', t('tab.monitor'))"
    >
      <UiIcon :icon="Activity" :size="16" />
    </button>
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'docker' }"
      type="button"
      :title="t('nav.docker')"
      @click="win.openKind('docker', t('tab.docker'))"
    >
      <UiIcon :icon="Container" :size="16" />
    </button>
    <button class="rail-btn" type="button" :title="t('nav.local')" @click="openLocal">
      <UiIcon :icon="Monitor" :size="16" />
    </button>
    <div class="spacer" />
    <button
      class="rail-btn"
      :class="{ active: win.activeTab?.kind === 'settings' }"
      type="button"
      :title="t('nav.settings')"
      @click="openSettingsWindow"
    >
      <UiIcon :icon="Settings" :size="16" />
    </button>
    <button
      class="rail-btn about-btn"
      :class="{ active: win.activeTab?.kind === 'about' }"
      type="button"
      :title="update.hasUpdate ? t('about.updateAvailable', { version: update.latestVersion }) : t('nav.about')"
      @click="openAboutWindow"
    >
      <UiIcon :icon="Info" :size="16" />
      <span v-if="update.hasUpdate" class="badge" aria-hidden="true" />
    </button>
  </aside>
</template>

<style scoped lang="scss">
.rail {
  width: $rail-width;
  flex-shrink: 0;
  background: var(--rail);
  color: var(--rail-text);
  border-right: 0;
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
.about-btn {
  position: relative;
}
.badge {
  position: absolute;
  top: 4px;
  right: 4px;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--danger);
  box-shadow: 0 0 0 1px var(--rail);
}
.spacer {
  flex: 1;
}
</style>
