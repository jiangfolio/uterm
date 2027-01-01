<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Search } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import OsLogo from "@/components/OsLogo.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { connectHost } from "@/services/connect";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";

const hosts = useHostsStore();
const win = useWindowStore();
const { t } = useI18n();
const keyword = ref("");

onMounted(() => hosts.load(""));

/** 标签标题跟标签栏同一套文案，避免出现 Vaults 这类内部名。 */
function tabTitle(tab: any) {
  if (tab?.kind === "vaults") return t("tab.hosts");
  if (tab?.kind === "sftp") return t("tab.sftp");
  if (tab?.kind === "snippets") return t("tab.snippets");
  if (tab?.kind === "monitor") return t("tab.monitor");
  if (tab?.kind === "docker") return t("tab.docker");
  if (tab?.kind === "settings") return t("tab.settings");
  if (tab?.kind === "about") return t("tab.about");
  if (tab?.kind === "newtab") return t("tab.newTab");
  return tab?.title || "";
}

function hostLine(host: any) {
  return `${host?.username || ""}@${host?.address || ""}`;
}

const query = computed(() => keyword.value.trim().toLowerCase());

const openTabs = computed(() =>
  win.tabs.filter((tab) => tab.id !== win.activeTabId && (!query.value || tabTitle(tab).toLowerCase().includes(query.value))),
);

function matchHost(host: any) {
  if (!query.value) {
    return true;
  }
  return `${host?.name || ""} ${host?.username || ""} ${host?.address || ""}`.toLowerCase().includes(query.value);
}

const recentHosts = computed(() => hosts.recent.filter(matchHost));
const allHosts = computed(() => hosts.hosts.filter(matchHost));

async function connect(host: any) {
  await connectHost(host);
}
</script>

<template>
  <!-- 新标签启动页：搜索、已打开标签、最近连接和主机卡片 -->
  <div class="newtab">
    <div class="wrap">
      <div class="search">
        <UiIcon :icon="Search" :size="16" />
        <UiInput v-model="keyword" :placeholder="t('newtab.search')" />
      </div>

      <section v-if="openTabs.length" class="block">
        <h3>{{ t("newtab.openTabs") }}</h3>
        <div class="chips">
          <button
            v-for="tab in openTabs"
            :key="tab.id"
            class="chip"
            type="button"
            @click="win.activate(tab.id)"
          >
            {{ tabTitle(tab) }}
          </button>
        </div>
      </section>

      <section class="block">
        <h3>{{ t("newtab.recent") }}</h3>
        <p v-if="!recentHosts.length" class="hint">{{ t("newtab.noRecent") }}</p>
        <div v-else class="cards">
          <button
            v-for="host in recentHosts"
            :key="host.id"
            class="card"
            type="button"
            @click="connect(host)"
          >
            <OsLogo :os-id="host.os_id" />
            <span class="meta">
              <strong>{{ host.name }}</strong>
              <small>{{ hostLine(host) }}</small>
            </span>
          </button>
        </div>
      </section>

      <section class="block">
        <h3>{{ t("newtab.allHosts") }}</h3>
        <p v-if="!allHosts.length" class="hint">{{ t("hosts.empty") }}</p>
        <div v-else class="cards">
          <button
            v-for="host in allHosts"
            :key="'all-' + host.id"
            class="card"
            type="button"
            @click="connect(host)"
          >
            <OsLogo :os-id="host.os_id" />
            <span class="meta">
              <strong>{{ host.name }}</strong>
              <small>{{ hostLine(host) }}</small>
            </span>
          </button>
        </div>
      </section>
    </div>
  </div>
</template>

<style scoped lang="scss">
.newtab {
  height: 100%;
  min-height: 0;
  overflow: auto;
  background: var(--bg);
}
.wrap {
  width: min(920px, calc(100% - 40px));
  margin: 28px auto 32px;
  display: grid;
  gap: 22px;
}
.search {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  padding: 0 12px;
  border: 0;
  border-radius: 10px;
  background: var(--bg-elevated);
  color: var(--text-muted);
  box-shadow: var(--card-shadow);
}
.search :deep(.ui-input) {
  border: 0;
  background: transparent;
  box-shadow: none;
  padding-left: 0;
}
.block {
  display: grid;
  gap: 10px;
}
.block h3 {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--text-muted);
}
.chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
.chip {
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: 999px;
  padding: 6px 12px;
  color: var(--text);
}
.chip:hover {
  background: var(--bg-hover);
  border-color: color-mix(in srgb, var(--accent) 35%, var(--border));
}
.chip:active {
  background: var(--bg-press);
}
.cards {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: 12px;
}
.card {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 72px;
  padding: 12px 14px;
  text-align: left;
  background: var(--bg-elevated);
  border: 0;
  border-radius: 14px;
  box-shadow: var(--card-shadow);
}
.card:hover {
  box-shadow: 0 6px 16px rgba(28, 28, 30, 0.08), 0 0 0 1px rgba(28, 28, 30, 0.05);
}
.card:active {
  background: var(--bg-muted);
}
.meta {
  min-width: 0;
  display: grid;
  gap: 4px;
}
.meta strong,
.meta small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta small {
  color: var(--text-muted);
  font-size: 12px;
}
.hint {
  margin: 0;
  color: var(--text-muted);
}
</style>
