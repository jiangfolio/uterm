<script setup lang="ts">
import { onMounted, onUnmounted } from "vue";
import { X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";
import SnippetEditor from "./SnippetEditor.vue";
import { useSnippetEditorStore } from "@/stores/snippetEditor";

const editor = useSnippetEditorStore();
const { t } = useI18n();

/** Esc 取消脚本片段编辑。 */
function onKey(event: KeyboardEvent) {
  if (!editor.open || event.key !== "Escape") {
    return;
  }
  event.preventDefault();
  editor.close(false);
}

onMounted(() => window.addEventListener("keydown", onKey));
onUnmounted(() => {
  window.removeEventListener("keydown", onKey);
  if (editor.open) {
    editor.close(false);
  }
});
</script>

<template>
  <!-- 片段新建/编辑：盖在当前窗口上，不再弹出系统窗口 -->
  <div v-if="editor.open" class="mask" @click="editor.close(false)">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ editor.title }}</strong>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="editor.close(false)">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <SnippetEditor :key="editor.seq" :snippet="editor.snippet" @close="editor.close" />
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 70;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(560px, calc(100% - 48px));
  max-height: min(520px, calc(100% - 48px));
  display: flex;
  flex-direction: column;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
}
header {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 16px 0;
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
.dialog :deep(.editor) {
  min-height: 0;
}
</style>
