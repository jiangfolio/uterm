<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import HostEditor from "@/modules/hosts/HostEditor.vue";
import HostKeyModal from "@/modules/hosts/HostKeyModal.vue";
import FileEditor from "@/modules/sftp/FileEditor.vue";
import SnippetEditor from "@/modules/snippets/SnippetEditor.vue";
import { windowApi } from "@/services/api";
import { useHostsStore } from "@/stores/hosts";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const hosts = useHostsStore();
const win = useWindowStore();
const { t } = useI18n();
const dialog = ref<any>(null);
const error = ref("");
const inputValue = ref("");
const payload = computed(() => {
  try {
    return JSON.parse(dialog.value?.payload || "{}");
  } catch {
    return {};
  }
});
let offRefresh: (() => void) | null = null;

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

async function loadDialog(dialogId: string) {
  dialog.value = await windowApi.GetDialog(dialogId);
  inputValue.value = payload.value.value || "";
  if (dialog.value?.kind === "host_picker") {
    await hosts.load();
  }
}

onMounted(async () => {
  // 1. 加载外观、平台和弹窗内容
  // 2. 输入框填入默认值
  // 3. 同类弹窗被再次打开时刷新内容，避免多开窗口
  await Promise.all([settings.load(), win.bootstrapPanel()]);
  const params = new URLSearchParams(window.location.search);
  const dialogId = params.get("dialog_id") || "";
  try {
    await loadDialog(dialogId);
  } catch (err: any) {
    error.value = err?.message || t("dialog.loadFailed");
  }
  offRefresh = Events.On("dialog:refresh", (ev: any) => {
    if (eventData(ev) === dialogId) {
      void loadDialog(dialogId);
    }
  });
});

onUnmounted(() => {
  offRefresh?.();
});

async function submit(ok: boolean, value = "") {
  if (!dialog.value?.dialog_id) {
    return;
  }
  await windowApi.SubmitDialog({
    dialog_id: dialog.value.dialog_id,
    kind: dialog.value.kind,
    ok,
    value,
  });
}
</script>

<template>
  <div class="panel-shell">
    <p v-if="error" class="hint">{{ error }}</p>
    <HostEditor
      v-else-if="dialog?.kind === 'host_editor'"
      :dialog-id="dialog.dialog_id"
      :host="payload"
    />
    <SnippetEditor
      v-else-if="dialog?.kind === 'snippet_editor'"
      :dialog-id="dialog.dialog_id"
      :snippet="payload"
    />
    <FileEditor
      v-else-if="dialog?.kind === 'file_editor'"
      :dialog-id="dialog.dialog_id"
      :file="payload"
    />
    <HostKeyModal
      v-else-if="dialog?.kind === 'host_key'"
      :dialog-id="dialog.dialog_id"
      :prompt="payload"
    />
    <div v-else-if="dialog?.kind === 'host_picker'" class="dialog-body">
      <div class="picker">
        <p v-if="!hosts.hosts.length" class="hint">{{ t("hosts.empty") }}</p>
        <button
          v-for="host in hosts.hosts"
          :key="host.id"
          type="button"
          @click="submit(true, host.id)"
        >
          <strong>{{ host.name }}</strong>
          <span>{{ host.username }}@{{ host.address }}</span>
        </button>
      </div>
      <div class="footer">
        <UiButton @click="submit(false)">{{ t("dialog.cancel") }}</UiButton>
      </div>
    </div>
    <div v-else-if="dialog?.kind === 'confirm'" class="dialog-body">
      <div class="form">
        <p>{{ payload.message }}</p>
      </div>
      <div class="footer">
        <UiButton @click="submit(false)">{{ t("dialog.cancel") }}</UiButton>
        <UiButton :variant="payload.danger ? 'danger' : 'primary'" @click="submit(true)">{{ t("dialog.ok") }}</UiButton>
      </div>
    </div>
    <div v-else-if="dialog" class="dialog-body">
      <div class="form">
        <UiInput v-model="inputValue" :placeholder="payload.placeholder || dialog.title" @keyup.enter="submit(true, inputValue)" />
      </div>
      <div class="footer">
        <UiButton @click="submit(false)">{{ t("dialog.cancel") }}</UiButton>
        <UiButton variant="primary" @click="submit(true, inputValue)">{{ t("dialog.ok") }}</UiButton>
      </div>
    </div>
  </div>
</template>

<style scoped lang="scss">
.panel-shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.dialog-body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.form,
.picker {
  flex: 1;
  min-height: 0;
  padding: 16px 20px;
  display: grid;
  gap: 12px;
  align-content: start;
  overflow: auto;
}
.picker button {
  display: grid;
  gap: 4px;
  text-align: left;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: $radius-sm;
  padding: 10px 12px;
}
.picker button:hover {
  background: var(--bg-hover);
  border-color: color-mix(in srgb, var(--accent) 35%, var(--border));
}
.picker button:active {
  background: var(--bg-press);
}
.picker span,
.hint {
  color: var(--text-muted);
  font-size: 12px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
</style>
