<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Pause, Play, RotateCcw, Search, Trash2, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import { sftpApi } from "@/services/api";
import { conflictDialog } from "@/services/dialog";
import { translateError } from "@/services/errors";
import { useTransferStore } from "@/stores/transfer";
import { useWindowStore } from "@/stores/window";

const { t } = useI18n();
const transfer = useTransferStore();
const win = useWindowStore();
const tab = ref("all");
const hostId = ref("");
const direction = ref("");
const keyword = ref("");
let resolvingConflict = "";

const tabs = computed(() => [
  { id: "all", label: t("transfer.all") },
  { id: "pending", label: t("transfer.pending") },
  { id: "running", label: t("transfer.running") },
  { id: "waiting", label: t("transfer.waiting") },
  { id: "done", label: t("transfer.done") },
  { id: "failed", label: t("transfer.failed") },
]);

const hostOptions = computed(() => {
  const seen = new Map<string, string>();
  for (const item of transfer.jobs) {
    if (item.host_id) {
      seen.set(item.host_id, item.host_name || item.host_id);
    }
  }
  return [{ value: "", label: t("transfer.allHosts") }, ...[...seen.entries()].map(([value, label]) => ({ value, label }))];
});

const directionOptions = computed(() => [
  { value: "", label: t("transfer.allDirections") },
  { value: "upload", label: t("transfer.upload") },
  { value: "download", label: t("transfer.download") },
]);

/** 按页签把任务状态归到传输中心的筛选分组。 */
function bucket(status: string) {
  if (status === "pending") {
    return "pending";
  }
  if (status === "running") {
    return "running";
  }
  if (status === "paused" || status === "waiting") {
    return "waiting";
  }
  if (status === "done" || status === "cancelled") {
    return "done";
  }
  return "failed";
}

const shown = computed(() =>
  transfer.jobs.filter((item) => {
    if (tab.value !== "all" && bucket(item.status) !== tab.value) {
      return false;
    }
    if (hostId.value && item.host_id !== hostId.value) {
      return false;
    }
    if (direction.value && item.direction !== direction.value) {
      return false;
    }
    const text = keyword.value.trim().toLowerCase();
    if (text && !String(item.name || "").toLowerCase().includes(text)) {
      return false;
    }
    return true;
  }),
);

function countOf(id: string) {
  if (id === "all") {
    return transfer.jobs.length;
  }
  return transfer.jobs.filter((item) => bucket(item.status) === id).length;
}

function statusText(item: any) {
  if (item.status === "cancelled") {
    return t("transfer.cancelled");
  }
  if (item.status === "paused" || item.status === "waiting") {
    return t("transfer.waiting");
  }
  if (item.status === "pending") {
    return t("transfer.pending");
  }
  if (item.status === "running") {
    return t("transfer.running");
  }
  if (item.status === "conflict") {
    return t("transfer.conflict");
  }
  if (item.status === "done") {
    return t("transfer.done");
  }
  return t("transfer.failed");
}

/** 单条任务进度百分比；已完成固定 100，避免结束后字节未对齐。 */
function jobPercent(item: any) {
  if (item?.status === "done") {
    return 100;
  }
  const total = Number(item?.total) || 0;
  if (total <= 0) {
    return 0;
  }
  return Math.max(0, Math.min(100, Math.round(((Number(item?.written) || 0) * 100) / total)));
}

/** 进行中和失败任务画出进度，已结束记录收成一行。 */
function showBar(item: any) {
  return item?.status === "running" || item?.status === "paused" || item?.status === "pending" || item?.status === "waiting" || item?.status === "conflict" || item?.status === "failed";
}

function isLive(item: any) {
  return item?.status === "pending" || item?.status === "running" || item?.status === "paused" || item?.status === "waiting" || item?.status === "conflict";
}

function canRetry(item: any) {
  return item?.status === "failed" || item?.status === "cancelled";
}

function canRemove(item: any) {
  return item?.status === "done" || item?.status === "failed" || item?.status === "cancelled";
}

const banner = computed(() =>
  transfer.activeCount ? t("transfer.active", { count: String(transfer.activeCount) }) : t("transfer.idle"),
);

const hasLive = computed(() => transfer.jobs.some((item) => isLive(item)));

async function run(action: () => Promise<any>) {
  try {
    await action();
    await transfer.load();
  } catch (err: any) {
    win.showToast(translateError(err?.message, t("sftp.actionFailed")));
  }
}

function directionText(direction: string) {
  if (direction === "upload") {
    return t("transfer.upload");
  }
  if (direction === "import") {
    return t("transfer.import");
  }
  return t("transfer.download");
}

/** 传输任务进入冲突态时询问覆盖、跳过或取消。 */
async function resolveConflictJob(job: any) {
  // 1. 同一任务只弹一次，避免列表刷新重复打开
  // 2. 把用户选择回传后端
  // 3. 取消则结束该任务
  if (!job?.id || resolvingConflict === job.id) {
    return;
  }
  resolvingConflict = job.id;
  try {
    const name = String(job.conflict_path || job.name || "");
    const result = await conflictDialog(t("sftp.conflictTitle"), t("sftp.conflictConfirm", { name }));
    const action = String(result?.action || "cancel");
    await sftpApi.ResolveTransferConflict(job.id, action, Boolean(result?.apply_all));
  } catch (err: any) {
    win.showToast(translateError(err?.message, t("sftp.actionFailed")));
    await sftpApi.ResolveTransferConflict(job.id, "cancel", false);
  } finally {
    resolvingConflict = "";
  }
}

watch(
  () => transfer.conflictJob,
  (job) => {
    if (job) {
      void resolveConflictJob(job);
    }
  },
);

/** Esc 关闭传输中心。 */
function onKey(event: KeyboardEvent) {
  if (!transfer.open || event.key !== "Escape") {
    return;
  }
  event.preventDefault();
  transfer.hide();
}

onMounted(() => {
  transfer.listen();
  window.addEventListener("keydown", onKey);
});
onUnmounted(() => {
  window.removeEventListener("keydown", onKey);
});
</script>

<template>
  <!-- 传输中心：紧凑列表，支持取消、重试和删除 -->
  <div v-if="transfer.open" class="mask" @click="transfer.hide()">
    <section class="dialog" @click.stop>
      <header>
        <div class="title">
          <strong>{{ t("transfer.title") }}</strong>
          <span>{{ banner }}</span>
        </div>
        <div class="head-actions">
          <button type="button" class="text-btn" :disabled="!transfer.jobs.length" @click="run(() => (transfer.paused ? sftpApi.ResumeAllTransfers() : sftpApi.PauseAllTransfers()))">
            {{ transfer.paused ? t("transfer.resumeAll") : t("transfer.pauseAll") }}
          </button>
          <button type="button" class="text-btn danger" :disabled="!hasLive" @click="run(() => sftpApi.CancelAllTransfers())">
            {{ t("transfer.cancelAll") }}
          </button>
          <button type="button" class="icon-btn" :title="t('tab.close')" @click="transfer.hide()">
            <UiIcon :icon="X" :size="16" />
          </button>
        </div>
      </header>
      <div class="tabs">
        <button v-for="item in tabs" :key="item.id" type="button" :class="{ active: tab === item.id }" @click="tab = item.id">
          {{ item.label }} {{ countOf(item.id) }}
        </button>
      </div>
      <div class="filters">
        <UiSelect v-model="hostId" :options="hostOptions" />
        <UiSelect v-model="direction" :options="directionOptions" />
        <label class="search">
          <UiIcon :icon="Search" :size="14" />
          <UiInput v-model="keyword" :placeholder="t('transfer.search')" />
        </label>
        <button type="button" class="icon-btn" :title="t('transfer.clear')" @click="run(() => sftpApi.ClearTransferRecords())">
          <UiIcon :icon="Trash2" :size="14" />
        </button>
      </div>
      <div class="body">
        <div v-if="!shown.length" class="empty">{{ t("transfer.empty") }}</div>
        <div v-else class="list">
          <article v-for="item in shown" :key="item.id">
            <div class="main">
              <div class="line">
                <strong>{{ item.name }}</strong>
                <em>{{ jobPercent(item) }}%</em>
              </div>
              <span>{{ item.host_name }} · {{ directionText(item.direction) }} · {{ statusText(item) }}</span>
              <div v-if="showBar(item)" class="progress">
                <span class="bar" aria-hidden="true"><i :style="{ width: `${jobPercent(item)}%` }" /></span>
              </div>
              <span v-if="item.error" class="error">{{ item.error }}</span>
            </div>
            <div class="row-actions">
              <UiButton v-if="item.status === 'running' || item.status === 'pending'" icon :title="t('transfer.pause')" @click="run(() => sftpApi.PauseTransfer(item.id))">
                <UiIcon :icon="Pause" :size="14" />
              </UiButton>
              <UiButton v-if="item.status === 'paused' || item.status === 'waiting'" icon :title="t('transfer.resume')" @click="run(() => sftpApi.ResumeTransfer(item.id))">
                <UiIcon :icon="Play" :size="14" />
              </UiButton>
              <UiButton v-if="isLive(item)" icon :title="t('transfer.cancel')" @click="run(() => sftpApi.CancelTransfer(item.id))">
                <UiIcon :icon="X" :size="14" />
              </UiButton>
              <UiButton v-if="canRetry(item)" icon :title="t('transfer.retry')" @click="run(() => sftpApi.RetryTransfer(item.id))">
                <UiIcon :icon="RotateCcw" :size="14" />
              </UiButton>
              <UiButton v-if="canRemove(item)" icon :title="t('transfer.remove')" @click="run(() => sftpApi.RemoveTransfer(item.id))">
                <UiIcon :icon="Trash2" :size="14" />
              </UiButton>
            </div>
          </article>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped lang="scss">
.mask {
  position: fixed;
  inset: 0;
  z-index: 50;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(560px, calc(100% - 48px));
  max-height: min(520px, calc(100% - 48px));
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px;
  border: 1px solid var(--border);
  border-radius: 16px;
  background: var(--bg-elevated);
  box-shadow: var(--shadow);
  font-size: 11px;
}
header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}
.title {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.title strong {
  color: var(--text);
  font-size: 13px;
  line-height: 1.2;
}
.title span {
  color: var(--text-muted);
  font-size: 11px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.head-actions {
  display: flex;
  align-items: center;
  gap: 4px;
  flex: none;
}
.text-btn,
.icon-btn {
  border: 0;
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  height: 28px;
  padding: 0 8px;
  border-radius: 8px;
  white-space: nowrap;
  font-size: 11px;
}
.icon-btn {
  width: 28px;
  padding: 0;
}
.text-btn.danger {
  color: var(--danger);
}
.text-btn:hover:not(:disabled),
.icon-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.text-btn.danger:hover:not(:disabled) {
  color: var(--danger);
}
.text-btn:disabled {
  opacity: 0.45;
}
.tabs {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.tabs button {
  height: 26px;
  border: 0;
  background: var(--bg-muted);
  color: var(--text-muted);
  border-radius: 999px;
  padding: 0 8px;
  font-size: 11px;
}
.tabs button.active {
  background: var(--accent);
  color: var(--accent-text);
}
.filters {
  display: flex;
  align-items: center;
  gap: 6px;
}
.filters :deep(.ui-select) {
  width: 112px;
  flex: 0 0 112px;
}
.filters :deep(.ui-select-trigger) {
  min-height: 28px;
  height: 28px;
  padding: 0 8px;
  border-radius: 8px;
  background: var(--bg);
  font-size: 11px;
}
.filters :deep(.ui-select-menu) {
  font-size: 11px;
}
.filters :deep(.ui-select-menu li) {
  padding: 6px 8px;
}
.filters :deep(.ui-select-menu li span) {
  white-space: nowrap;
}
.search {
  flex: 1;
  min-width: 0;
  height: 28px;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 8px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg);
  color: var(--text-muted);
}
.search :deep(.ui-input) {
  height: 26px;
  border: 0;
  background: transparent;
  box-shadow: none;
  padding: 0;
  font-size: 11px;
}
.body {
  flex: 1;
  min-height: 160px;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
.list article {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 8px 8px 10px;
  border-radius: 10px;
  background: var(--bg);
}
.main {
  min-width: 0;
  display: grid;
  gap: 2px;
  flex: 1;
}
.line {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}
.main strong,
.main span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.main strong {
  font-size: 12px;
}
.line em,
.main span,
.empty {
  color: var(--text-muted);
  font-size: 11px;
  font-style: normal;
}
.main .error {
  color: var(--danger);
}
.progress {
  min-width: 0;
}
.progress .bar {
  display: block;
  height: 3px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--bg-muted);
}
.progress .bar i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
}
.row-actions {
  display: flex;
  gap: 4px;
  flex: none;
}
.row-actions :deep(.ui-btn.icon) {
  width: 28px;
  height: 28px;
  min-width: 28px;
  min-height: 28px;
}
.empty {
  flex: 1;
  display: grid;
  place-items: center;
  min-height: 0;
}
</style>
