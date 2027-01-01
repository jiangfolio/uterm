<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { Search, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import OsLogo from "@/components/OsLogo.vue";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { useHostPickerStore } from "@/stores/hostPicker";

const picker = useHostPickerStore();
const { t } = useI18n();
const keyword = ref("");
const rootEl = ref<HTMLElement | null>(null);

const query = computed(() => keyword.value.trim().toLowerCase());
/** 按名称、用户或地址过滤主机。 */
const shown = computed(() =>
  picker.hosts.filter((host) => {
    if (!query.value) {
      return true;
    }
    const text = `${host?.name || ""} ${host?.username || ""} ${host?.address || ""}`.toLowerCase();
    return text.includes(query.value);
  }),
);

watch(
  () => picker.open,
  async (open) => {
    if (!open) {
      return;
    }
    // 1. 打开时清空上次搜索
    // 2. 把焦点放到搜索框，方便直接输入
    keyword.value = "";
    await nextTick();
    (rootEl.value?.querySelector("input") as HTMLInputElement | null)?.focus();
  },
);

/** 主机副标题：用户和地址。 */
function hostLine(host: any) {
  return `${host?.username || ""}@${host?.address || ""}`;
}

/** 搜索结果只剩一台时，回车直接选中。 */
function onSearchEnter() {
  if (shown.value.length === 1) {
    picker.choose(shown.value[0].id);
  }
}

/** Esc 取消选择。 */
function onKey(event: KeyboardEvent) {
  if (picker.open && event.key === "Escape") {
    event.preventDefault();
    picker.cancel();
  }
}

onMounted(() => window.addEventListener("keydown", onKey));
onUnmounted(() => {
  window.removeEventListener("keydown", onKey);
  if (picker.open) {
    picker.cancel();
  }
});
</script>

<template>
  <!-- 主机选择：盖在当前窗口上，不再弹出系统窗口 -->
  <div v-if="picker.open" ref="rootEl" class="mask" @click="picker.cancel()">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ picker.title || t("sftp.selectHost") }}</strong>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="picker.cancel()">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <div class="search">
        <UiIcon :icon="Search" :size="15" />
        <UiInput v-model="keyword" :placeholder="t('hosts.search')" @keyup.enter="onSearchEnter" />
      </div>
      <p v-if="!picker.hosts.length" class="hint">{{ t("hosts.empty") }}</p>
      <p v-else-if="!shown.length" class="hint">{{ t("hosts.noMatch") }}</p>
      <div v-else class="list">
        <button v-for="host in shown" :key="host.id" type="button" class="host" @click="picker.choose(host.id)">
          <OsLogo :os-id="host.os_id" />
          <span class="meta">
            <strong>{{ host.name }}</strong>
            <small>{{ hostLine(host) }}</small>
          </span>
        </button>
      </div>
      <footer>
        <UiButton @click="picker.cancel()">{{ t("dialog.cancel") }}</UiButton>
      </footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 60;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(420px, calc(100% - 48px));
  max-height: min(560px, calc(100% - 48px));
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
header strong {
  font-size: 15px;
}
.icon-close {
  width: 28px;
  height: 28px;
  display: grid;
  place-items: center;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
}
.icon-close:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.search {
  height: 34px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  border-radius: 10px;
  background: var(--bg);
  color: var(--text-muted);
  box-shadow: var(--card-shadow);
}
.search :deep(.ui-input) {
  height: 32px;
  padding-left: 0;
  border: 0;
  background: transparent;
  box-shadow: none;
}
.list {
  min-height: 0;
  overflow: auto;
  display: grid;
  gap: 8px;
}
.host {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  border: 0;
  border-radius: 12px;
  background: var(--bg);
  padding: 10px 12px;
  text-align: left;
  box-shadow: var(--card-shadow);
}
.host:hover {
  background: var(--bg-hover);
}
.meta {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.meta strong,
.meta small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta small,
.hint {
  color: var(--text-muted);
  font-size: 12px;
}
.hint {
  margin: 0;
  padding: 24px 8px;
  text-align: center;
}
footer {
  display: flex;
  justify-content: flex-end;
}
</style>
