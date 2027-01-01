<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref } from "vue";
import { basicSetup, EditorView } from "codemirror";
import { EditorState } from "@codemirror/state";
import { LanguageDescription } from "@codemirror/language";
import { languages } from "@codemirror/language-data";
import { oneDark } from "@codemirror/theme-one-dark";
import { keymap } from "@codemirror/view";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import { sftpApi, windowApi } from "@/services/api";
import { confirmDialog } from "@/services/dialog";
import { useWindowStore } from "@/stores/window";

const props = defineProps({
  dialogId: { type: String, required: true },
  file: { type: Object, default: () => ({}) },
});
const emit = defineEmits(["ready"]);

const win = useWindowStore();
const { t } = useI18n();
const hostEl = ref<HTMLElement | null>(null);
const loading = ref(true);
const saving = ref(false);
const error = ref("");
const dirty = ref(false);
let view: EditorView | null = null;
let original = "";
let loadSeq = 0;
let hostObserver: ResizeObserver | null = null;

/** 按文件名匹配 CodeMirror 语言包。 */
async function languageExt(name: string) {
  const found = LanguageDescription.matchFilename(languages, name);
  if (!found) {
    return [];
  }
  return [await found.load()];
}

async function close(ok: boolean) {
  await windowApi.SubmitDialog({
    dialog_id: props.dialogId,
    kind: "file_editor",
    ok,
    value: "",
  });
}

/** 编辑区始终占满剩余高度，避免加载前后窗口内容先缩后撑。 */
function measureEditor() {
  view?.requestMeasure();
}

async function loadFile() {
  // 1. 按本地或远端读取文本，过期结果直接丢弃
  // 2. 在已占满高度的宿主上创建暗黑主题编辑器并套用语法高亮
  // 3. 记录原文，便于判断是否有未保存修改
  const seq = ++loadSeq;
  loading.value = true;
  error.value = "";
  try {
    const remote = Boolean(props.file?.remote);
    const path = String(props.file?.path || "");
    const data = remote
      ? await sftpApi.ReadRemote(String(props.file?.client_id || ""), path)
      : await sftpApi.ReadLocal(path);
    if (seq !== loadSeq) {
      return;
    }
    original = String(data?.content || "");
    const lang = await languageExt(String(props.file?.name || path));
    if (seq !== loadSeq) {
      return;
    }
    loading.value = false;
    await nextTick();
    if (seq !== loadSeq) {
      return;
    }
    view?.destroy();
    if (!hostEl.value) {
      return;
    }
    view = new EditorView({
      parent: hostEl.value,
      state: EditorState.create({
        doc: original,
        extensions: [
          basicSetup,
          oneDark,
          ...lang,
          EditorView.theme({
            "&": { height: "100%" },
            ".cm-scroller": { overflow: "auto" },
          }),
          keymap.of([
            {
              key: "Mod-s",
              run: () => {
                void save();
                return true;
              },
            },
          ]),
          EditorView.updateListener.of((update) => {
            if (update.docChanged) {
              dirty.value = view ? view.state.doc.toString() !== original : false;
            }
          }),
        ],
      }),
    });
    dirty.value = false;
    measureEditor();
    requestAnimationFrame(() => {
      measureEditor();
    });
  } catch (err: any) {
    if (seq !== loadSeq) {
      return;
    }
    error.value = err?.message || t("sftp.openFailed");
  } finally {
    if (seq === loadSeq) {
      loading.value = false;
    }
  }
}

async function save() {
  if (!view || saving.value) {
    return;
  }
  saving.value = true;
  try {
    const content = view.state.doc.toString();
    const remote = Boolean(props.file?.remote);
    const path = String(props.file?.path || "");
    if (remote) {
      await sftpApi.WriteRemote(String(props.file?.client_id || ""), path, content);
    } else {
      await sftpApi.WriteLocal(path, content);
    }
    original = content;
    dirty.value = false;
    win.showToast(t("sftp.saved"));
  } catch (err: any) {
    win.showToast(err?.message || t("sftp.saveFailed"));
  } finally {
    saving.value = false;
  }
}

async function requestClose() {
  if (dirty.value && !(await confirmDialog(t("sftp.unsaved"), t("sftp.unsavedConfirm"), true))) {
    return;
  }
  await close(false);
}

onMounted(async () => {
  // 1. 先把满高编辑区交给窗口，再开始读文件
  // 2. 宿主尺寸变化时重新测量，避免隐藏窗口显示后高度停在初始值
  await nextTick();
  emit("ready");
  if (hostEl.value && typeof ResizeObserver !== "undefined") {
    hostObserver = new ResizeObserver(() => {
      measureEditor();
    });
    hostObserver.observe(hostEl.value);
  }
  void loadFile();
});

onBeforeUnmount(() => {
  loadSeq += 1;
  hostObserver?.disconnect();
  hostObserver = null;
  view?.destroy();
  view = null;
});
</script>

<template>
  <!-- 在线编辑：编辑区从首帧就占满剩余高度，加载提示叠在上面 -->
  <div class="editor">
    <div class="path">{{ file.path }}</div>
    <div class="stage">
      <div ref="hostEl" class="cm-host" />
      <p v-if="loading" class="hint overlay">{{ t("sftp.loadingFile") }}</p>
      <p v-else-if="error" class="hint overlay error">{{ error }}</p>
    </div>
    <p v-if="win.toast" class="toast">{{ win.toast }}</p>
    <div class="footer">
      <UiButton @click="requestClose">{{ t("dialog.cancel") }}</UiButton>
      <UiButton variant="primary" :disabled="saving || loading || Boolean(error)" @click="save">
        {{ saving ? t("sftp.saving") : t("sftp.save") }}
      </UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.editor {
  flex: 1;
  min-height: 0;
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #282c34;
  color: #abb2bf;
}
.path {
  flex-shrink: 0;
  padding: 10px 16px;
  border-bottom: 1px solid #3a3f4b;
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.stage {
  position: relative;
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
}
.cm-host {
  flex: 1;
  min-height: 0;
  overflow: hidden;
}
.cm-host :deep(.cm-editor),
.cm-host :deep(.cm-scroller) {
  height: 100%;
}
.cm-host :deep(.cm-scroller) {
  overflow: auto;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
.hint,
.toast {
  margin: 0;
  padding: 16px;
}
.hint.overlay {
  position: absolute;
  inset: 0;
  background: #282c34;
}
.hint.error {
  color: #e06c75;
}
.toast {
  color: #98c379;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 16px;
  border-top: 1px solid #3a3f4b;
  background: #21252b;
}
</style>
