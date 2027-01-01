<script setup lang="ts">
import { onMounted, ref } from "vue";
import { X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import { monitorApi } from "@/services/api";
import { writeClipboard } from "@/services/clipboard";
import { useWindowStore } from "@/stores/window";

const props = defineProps({
  hostId: { type: String, default: "" },
  hostName: { type: String, default: "" },
});
const emit = defineEmits(["close", "verified"]);
const { t } = useI18n();
const win = useWindowStore();
const step = ref(1);
const loading = ref(false);
const exporting = ref(false);
const verifying = ref(false);
const error = ref("");
const exportedPath = ref("");
const guide = ref<any>(null);
const verifyText = ref("");

async function loadGuide() {
  // 1. 向后端探测远端架构并取安装命令
  // 2. 失败时停在第一步并展示原因
  loading.value = true;
  error.value = "";
  try {
    guide.value = await monitorApi.ManualInstallGuide(props.hostId);
  } catch (err: any) {
    error.value = err?.message || t("monitor.installFailed");
  } finally {
    loading.value = false;
  }
}

async function exportAgent() {
  // 1. 按远端架构导出内置 Agent
  // 2. 用户取消保存时保持当前步骤
  exporting.value = true;
  error.value = "";
  try {
    const path = await monitorApi.ExportAgent(props.hostId);
    if (path) {
      exportedPath.value = String(path);
      win.showToast(t("monitor.agentExported"));
    }
  } catch (err: any) {
    error.value = err?.message || t("monitor.exportAgentFailed");
  } finally {
    exporting.value = false;
  }
}

async function copyCommands() {
  const text = String(guide.value?.commands || "");
  if (!text) {
    return;
  }
  try {
    await writeClipboard(text);
    win.showToast(t("monitor.copied"));
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.copyFailed"));
  }
}

async function verifyInstall() {
  // 1. 经 SSH 检查约定路径上的 Agent
  // 2. 成功后通知列表刷新状态
  verifying.value = true;
  error.value = "";
  verifyText.value = "";
  try {
    const status = await monitorApi.VerifyManualInstall(props.hostId);
    if (!status?.installed) {
      error.value = t("monitor.verifyFailed");
      return;
    }
    verifyText.value = t("monitor.verifyOk");
    emit("verified");
  } catch (err: any) {
    error.value = err?.message || t("monitor.verifyFailed");
  } finally {
    verifying.value = false;
  }
}

function nextStep() {
  if (step.value < 3) {
    step.value += 1;
  }
}

function prevStep() {
  if (step.value > 1) {
    step.value -= 1;
  }
}

onMounted(() => {
  void loadGuide();
});
</script>

<template>
  <div class="mask" @click="emit('close')">
    <section class="dialog" @click.stop>
      <header>
        <div>
          <strong>{{ t("monitor.manualInstall") }}</strong>
          <span>{{ hostName || hostId }}</span>
        </div>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="emit('close')">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <p class="steps">{{ t("monitor.installStep", { step, total: 3 }) }}</p>
      <p v-if="error" class="error">{{ error }}</p>
      <p v-else-if="loading" class="muted">{{ t("hosts.loading") }}</p>
      <div v-else class="body">
        <template v-if="step === 1">
          <p>{{ t("monitor.manualInstallHint") }}</p>
          <p class="muted">{{ t("monitor.remoteArch") }} {{ guide?.arch || "--" }} · {{ guide?.file_name || "uterm-agent" }}</p>
          <p v-if="exportedPath" class="muted">{{ exportedPath }}</p>
          <UiButton :disabled="exporting || !guide" @click="exportAgent">{{ exporting ? t("monitor.exporting") : t("monitor.exportAgent") }}</UiButton>
        </template>
        <template v-else-if="step === 2">
          <p>{{ t("monitor.manualInstallCopy") }}</p>
          <p class="muted">{{ t("monitor.remotePath") }} {{ guide?.remote_path }}</p>
          <pre>{{ guide?.commands }}</pre>
          <UiButton @click="copyCommands">{{ t("monitor.copyCommands") }}</UiButton>
        </template>
        <template v-else>
          <p>{{ t("monitor.manualInstallVerify") }}</p>
          <p v-if="verifyText" class="ok">{{ verifyText }}</p>
          <UiButton variant="primary" :disabled="verifying" @click="verifyInstall">{{ verifying ? t("monitor.verifying") : t("monitor.verifyInstall") }}</UiButton>
        </template>
      </div>
      <footer>
        <UiButton @click="emit('close')">{{ t("dialog.cancel") }}</UiButton>
        <div class="nav">
          <UiButton v-if="step > 1" @click="prevStep">{{ t("monitor.prevStep") }}</UiButton>
          <UiButton v-if="step < 3" variant="primary" :disabled="!guide" @click="nextStep">{{ t("monitor.nextStep") }}</UiButton>
        </div>
      </footer>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 80;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(560px, calc(100% - 48px));
  max-height: calc(100% - 48px);
  overflow: hidden;
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 16px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
}
header,
footer,
.nav {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
header span,
.steps,
.muted {
  color: var(--text-muted);
  font-size: 12px;
}
header div {
  display: grid;
  gap: 2px;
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
.body {
  min-height: 0;
  overflow: auto;
  display: grid;
  gap: 10px;
}
.body p,
.steps {
  margin: 0;
}
pre {
  margin: 0;
  padding: 10px;
  overflow: auto;
  border: 1px solid var(--border);
  background: var(--bg);
  font-size: 12px;
  white-space: pre-wrap;
}
.error,
.ok {
  margin: 0;
  font-size: 12px;
}
.error {
  color: var(--danger);
}
.ok {
  color: var(--success, #268a45);
}
footer {
  justify-content: space-between;
}
</style>
