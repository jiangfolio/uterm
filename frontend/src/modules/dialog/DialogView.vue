<script setup lang="ts">
import { computed, defineAsyncComponent, nextTick, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import HostKeyModal from "@/modules/hosts/HostKeyModal.vue";
import { windowApi } from "@/services/api";
import { revealCurrentWindow } from "@/services/panel";
import { useHostsStore } from "@/stores/hosts";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const HostEditor = defineAsyncComponent(() => import("@/modules/hosts/HostEditor.vue"));
const FileEditor = defineAsyncComponent(() => import("@/modules/sftp/FileEditor.vue"));
const SnippetEditor = defineAsyncComponent(() => import("@/modules/snippets/SnippetEditor.vue"));

const settings = useSettingsStore();
const hosts = useHostsStore();
const win = useWindowStore();
const { t } = useI18n();
const dialog = ref<any>(null);
const error = ref("");
const loading = ref(true);
const inputValue = ref("");
const payload = computed(() => {
  try {
    return JSON.parse(dialog.value?.payload || "{}");
  } catch {
    return {};
  }
});
const pickerHosts = computed(() => {
  if (Array.isArray(payload.value.hosts)) {
    return payload.value.hosts;
  }
  return hosts.hosts;
});
const editorKey = computed(() => `${dialog.value?.dialog_id || ""}:${dialog.value?.payload || ""}`);
const fileEditorReady = ref(false);
let offRefresh: (() => void) | null = null;
let offSettings: (() => void) | null = null;

/** 文件编辑器首帧布局完成后再显示窗口，避免先看到缩矮再撑高。 */
function markFileEditorReady() {
  fileEditorReady.value = true;
}

/** 等待文件编辑器就绪；超时仍显示，避免窗口一直隐藏。 */
async function waitFileEditorReady() {
  // 1. 非文件编辑弹窗不等待
  // 2. 已就绪则立刻返回
  // 3. 超时后也继续显示，保证失败路径能看到错误
  if (dialog.value?.kind !== "file_editor") {
    return;
  }
  if (fileEditorReady.value) {
    return;
  }
  const started = Date.now();
  while (!fileEditorReady.value && Date.now() - started < 2500) {
    await new Promise((resolve) => {
      setTimeout(resolve, 16);
    });
  }
}

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

async function loadDialog(dialogId: string) {
  fileEditorReady.value = false;
  dialog.value = await windowApi.GetDialog(dialogId);
  inputValue.value = payload.value.value || "";
  if (dialog.value?.kind === "host_picker" && !Array.isArray(payload.value.hosts)) {
    await hosts.load("");
  }
}

onMounted(async () => {
  // 1. 并行加载外观、窗口信息和弹窗内容
  // 2. 主机选择若已带列表则立刻渲染，否则再拉一次
  // 3. 内容就绪后显示窗口；再次打开时刷新内容
  const params = new URLSearchParams(window.location.search);
  const dialogId = params.get("dialog_id") || "";
  const kind = params.get("kind") || "";
  const tasks: Promise<any>[] = [settings.load(), win.bootstrapPanel(), loadDialog(dialogId)];
  if (kind === "host_picker" || kind === "host_editor") {
    tasks.push(hosts.load(""));
  }
  try {
    await Promise.all(tasks);
  } catch (err: any) {
    error.value = err?.message || t("dialog.loadFailed");
  } finally {
    loading.value = false;
    await nextTick();
    await waitFileEditorReady();
    await revealCurrentWindow();
  }
  offRefresh = Events.On("dialog:refresh", (ev: any) => {
    if (eventData(ev) === dialogId) {
      void loadDialog(dialogId).catch((err: any) => {
        error.value = err?.message || t("dialog.loadFailed");
      });
    }
  });
  offSettings = Events.On("settings:changed", () => {
    void settings.load();
  });
});

onUnmounted(() => {
  offRefresh?.();
  offSettings?.();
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
    <p v-else-if="loading && !dialog" class="hint">{{ t("dialog.loading") }}</p>
    <HostEditor
      v-else-if="dialog?.kind === 'host_editor'"
      :key="editorKey"
      :dialog-id="dialog.dialog_id"
      :host="payload"
    />
    <SnippetEditor
      v-else-if="dialog?.kind === 'snippet_editor'"
      :key="editorKey"
      :dialog-id="dialog.dialog_id"
      :snippet="payload"
    />
    <FileEditor
      v-else-if="dialog?.kind === 'file_editor'"
      :key="editorKey"
      :dialog-id="dialog.dialog_id"
      :file="payload"
      @ready="markFileEditorReady"
    />
    <HostKeyModal
      v-else-if="dialog?.kind === 'host_key'"
      :dialog-id="dialog.dialog_id"
      :prompt="payload"
    />
    <div v-else-if="dialog?.kind === 'host_picker'" class="dialog-body">
      <div class="picker">
        <p v-if="!pickerHosts.length && hosts.loading" class="hint">{{ t("hosts.loading") }}</p>
        <p v-else-if="!pickerHosts.length" class="hint">{{ t("hosts.empty") }}</p>
        <button
          v-for="host in pickerHosts"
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
        <p class="confirm-message">{{ payload.message }}</p>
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
.panel-shell > :deep(.editor) {
  flex: 1;
  min-height: 0;
  height: 100%;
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
  border: 0;
  background: var(--bg-elevated);
  border-radius: 12px;
  padding: 10px 12px;
  box-shadow: var(--card-shadow);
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
.hint {
  padding: 16px 20px;
}
.confirm-message {
  margin: 0;
  white-space: pre-wrap;
  word-break: break-word;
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
