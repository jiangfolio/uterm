<script setup lang="ts">
import { computed, onMounted, onUnmounted } from "vue";
import { Events } from "@wailsio/runtime";
import { Pencil, Plus, Trash2 } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { snippetApi } from "@/services/api";
import { confirmDialog, openSnippetEditor } from "@/services/dialog";
import { sendTerminalInput } from "@/services/terminalStream";
import { useSnippetsStore } from "@/stores/snippets";
import { useWindowStore } from "@/stores/window";

const snippets = useSnippetsStore();
const win = useWindowStore();
const { t } = useI18n();
let offChanged: (() => void) | null = null;
const autoItems = computed(() => snippets.visible.filter((item) => item.auto_run !== false));
const manualItems = computed(() => snippets.visible.filter((item) => item.auto_run === false));

onMounted(() => {
  void snippets.load();
  offChanged = Events.On("snippets:changed", () => snippets.load());
});
onUnmounted(() => {
  offChanged?.();
});

function runSnippet(item: any) {
  // 1. 当前必须是仍存活的终端标签
  // 2. 立刻执行则补回车；非立刻执行只填入命令，去掉末尾换行
  const tab = win.activeTab;
  if (!tab || tab.kind !== "terminal" || !tab.session_id || win.closedSessions[tab.session_id]) {
    win.showToast(t("snippet.needTerminal"));
    return;
  }
  const command = String(item?.command || "");
  if (!command) {
    return;
  }
  const autoRun = item?.auto_run !== false;
  if (!autoRun) {
    sendTerminalInput(tab.session_id, command.replace(/[\r\n]+$/, ""));
    return;
  }
  sendTerminalInput(tab.session_id, command.endsWith("\n") || command.endsWith("\r") ? command : `${command}\r`);
}

async function removeSnippet(item: any) {
  if (!item?.id) {
    return;
  }
  if (!(await confirmDialog(t("snippet.delete"), t("snippet.deleteConfirm", { name: item.name }), true))) {
    return;
  }
  try {
    await snippetApi.DeleteSnippet(item.id);
    await snippets.load();
  } catch (err: any) {
    win.showToast(err?.message || t("snippet.deleteFailed"));
  }
}
</script>

<template>
  <div class="panel">
    <div class="toolbar">
      <UiInput v-model="snippets.keyword" :placeholder="t('snippet.search')" />
      <UiButton variant="primary" icon :title="t('snippet.create')" @click="openSnippetEditor({}, t('snippet.create'))">
        <UiIcon :icon="Plus" :size="16" />
      </UiButton>
    </div>
    <!-- 空态、加载和错误提示：占满工具栏下方区域并居中 -->
    <p v-if="snippets.loading" class="hint">{{ t("snippet.loading") }}</p>
    <p v-else-if="snippets.error" class="hint">{{ snippets.error }}</p>
    <p v-else-if="!snippets.visible.length" class="hint">{{ t("snippet.empty") }}</p>
    <div v-else class="list">
      <section v-if="autoItems.length" class="group">
        <h4>{{ t("snippet.autoRun") }}</h4>
        <article v-for="item in autoItems" :key="item.id" class="item">
          <button class="main" type="button" @click="runSnippet(item)">
            <strong>{{ item.name }}</strong>
            <span>{{ item.command }}</span>
          </button>
          <button class="icon" type="button" :title="t('snippet.edit')" @click="openSnippetEditor(item, t('snippet.edit'))">
            <UiIcon :icon="Pencil" :size="14" />
          </button>
          <button class="icon" type="button" :title="t('snippet.delete')" @click="removeSnippet(item)">
            <UiIcon :icon="Trash2" :size="14" />
          </button>
        </article>
      </section>
      <section v-if="manualItems.length" class="group">
        <h4>{{ t("snippet.manualRun") }}</h4>
        <article v-for="item in manualItems" :key="item.id" class="item">
          <button class="main" type="button" @click="runSnippet(item)">
            <strong>{{ item.name }}</strong>
            <span>{{ item.command }}</span>
          </button>
          <button class="icon" type="button" :title="t('snippet.edit')" @click="openSnippetEditor(item, t('snippet.edit'))">
            <UiIcon :icon="Pencil" :size="14" />
          </button>
          <button class="icon" type="button" :title="t('snippet.delete')" @click="removeSnippet(item)">
            <UiIcon :icon="Trash2" :size="14" />
          </button>
        </article>
      </section>
    </div>
  </div>
</template>

<style scoped lang="scss">
.panel {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: 12px;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}
.toolbar :deep(.ui-input) {
  font-size: 12px;
  border-radius: 8px;
}
.group {
  display: grid;
  gap: 6px;
}
.group h4 {
  margin: 0;
  padding: 0 2px;
  font-size: 12px;
  font-weight: 600;
  color: var(--text-muted);
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: grid;
  gap: 12px;
  align-content: start;
}
.item {
  display: flex;
  align-items: center;
  gap: 2px;
  padding: 2px 4px 2px 2px;
  border: 0;
  border-radius: 10px;
  background: var(--bg);
  box-shadow: var(--card-shadow);
}
.item:hover {
  background: var(--bg-hover);
}
.main {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  text-align: left;
  padding: 8px 10px;
}
.main strong,
.main span {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.main strong {
  font-size: 13px;
  font-weight: 600;
  line-height: 1.3;
}
.main span {
  margin-top: 2px;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.3;
}
.icon {
  width: 32px;
  height: 32px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
  flex-shrink: 0;
}
.icon:hover {
  background: var(--bg-elevated);
  color: var(--text);
}
.hint {
  flex: 1;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: var(--text-muted);
  font-size: 12px;
}
</style>
