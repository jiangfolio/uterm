<script setup lang="ts">
import { onMounted, reactive, watch } from "vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import { snippetApi, windowApi } from "@/services/api";
import { useWindowStore } from "@/stores/window";

const props = defineProps({
  dialogId: { type: String, default: "" },
  snippet: { type: Object, default: () => ({}) },
});
const emit = defineEmits(["close"]);

const win = useWindowStore();
const { t } = useI18n();
const form = reactive({
  id: "",
  name: "",
  command: "",
  remark: "",
  auto_run: true,
});

function fillForm(item: any) {
  form.id = item?.id || "";
  form.name = item?.name || "";
  form.command = item?.command || "";
  form.remark = item?.remark || "";
  form.auto_run = item?.auto_run !== false;
}

onMounted(() => fillForm(props.snippet));
watch(
  () => props.snippet,
  (item) => fillForm(item || {}),
  { deep: true },
);

/** 关闭编辑：系统弹窗走回传，当前窗口浮层走事件。 */
async function close(ok: boolean) {
  if (props.dialogId) {
    await windowApi.SubmitDialog({
      dialog_id: props.dialogId,
      kind: "snippet_editor",
      ok,
      value: "",
    });
    return;
  }
  emit("close", Boolean(ok));
}

async function save() {
  try {
    await snippetApi.SaveSnippet({
      id: form.id,
      name: form.name,
      command: form.command,
      remark: form.remark,
      auto_run: Boolean(form.auto_run),
    });
    await close(true);
  } catch (err: any) {
    win.showToast(err?.message || t("snippet.saveFailed"));
  }
}
</script>

<template>
  <!-- 片段编辑：内容区滚动，底部操作栏固定 -->
  <div class="editor">
    <div class="form">
      <label>
        <span>{{ t("snippet.name") }}</span>
        <UiInput v-model="form.name" />
      </label>
      <label>
        <span>{{ t("snippet.command") }}</span>
        <textarea v-model="form.command" rows="8" />
      </label>
      <label>
        <span>{{ t("snippet.remark") }}</span>
        <UiInput v-model="form.remark" />
      </label>
      <!-- 立刻执行开关：勾选样式与权限弹窗一致 -->
      <label class="row">
        <input v-model="form.auto_run" type="checkbox" />
        <i />
        <span>{{ t("snippet.autoRunHint") }}</span>
      </label>
      <p v-if="win.toast" class="toast">{{ win.toast }}</p>
    </div>
    <div class="footer">
      <UiButton @click="close(false)">{{ t("dialog.cancel") }}</UiButton>
      <UiButton variant="primary" @click="save">{{ t("dialog.ok") }}</UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.editor {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.form {
  flex: 1;
  min-height: 0;
  display: grid;
  gap: 12px;
  align-content: start;
  padding: 18px 20px;
  overflow: auto;
}
label {
  display: grid;
  gap: 6px;
}
label span {
  font-size: 13px;
  color: var(--text-muted);
}
.row {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 32px;
  cursor: pointer;
}
.row span {
  color: var(--text);
}
.row input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}
.row i {
  width: 16px;
  height: 16px;
  display: grid;
  place-items: center;
  flex: none;
  border: 1.5px solid color-mix(in srgb, var(--text-muted) 45%, var(--border));
  border-radius: 5px;
  background: var(--bg-elevated);
}
.row input:checked + i {
  border-color: var(--accent);
  background: var(--accent);
}
.row input:checked + i::after {
  content: "";
  width: 4px;
  height: 8px;
  margin-top: -1px;
  border: solid var(--accent-text);
  border-width: 0 1.5px 1.5px 0;
  transform: rotate(45deg);
}
.row input:focus-visible + i {
  box-shadow: var(--focus);
}
textarea {
  width: 100%;
  resize: vertical;
  min-height: 140px;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: $radius-sm;
  padding: 8px 10px;
  outline: none;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
textarea:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
.toast {
  margin: 0;
  color: var(--danger);
  font-size: 12px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 0;
  background: var(--bg);
}
</style>
