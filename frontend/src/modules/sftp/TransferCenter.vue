<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { ArrowUpDown, Pause, Play, Search, Trash2, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import { sftpApi } from "@/services/api";
import { conflictDialog } from "@/services/dialog";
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

/** 进行中、暂停和已结束的任务都画出进度条，失败任务保留当时进度。 */
function showBar(item: any) {
  return item?.status !== "cancelled";
}

const banner = computed(() =>
  transfer.activeCount ? t("transfer.active", { count: String(transfer.activeCount) }) : t("transfer.idle"),
);

async function run(action: () => Promise<any>) {
  try {
    await action();
    await transfer.load();
  } catch (err: any) {
    win.showToast(err?.message || t("sftp.actionFailed"));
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
    win.showToast(err?.message || t("sftp.actionFailed"));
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

onMounted(() => {
  transfer.listen();
});
</script>

<template>
  <!-- 传输中心：汇总所有连接的上传下载记录 -->
  <div v-if="transfer.open" class="mask" @click="transfer.hide()">
    <section class="dialog" @click.stop>
      <header>
        <div class="title">
          <span class="title-icon">
            <UiIcon :icon="ArrowUpDown" :size="16" />
          </span>
          <div>
            <strong>{{ t("transfer.title") }}</strong>
            <p>{{ t("transfer.subtitle") }}</p>
          </div>
        </div>
        <button type="button" class="icon-btn" :title="t('sftp.cancel')" @click="transfer.hide()">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <div class="banner">
        <span>{{ banner }}</span>
        <div class="banner-actions">
          <UiButton :disabled="!transfer.jobs.length" @click="run(() => (transfer.paused ? sftpApi.ResumeAllTransfers() : sftpApi.PauseAllTransfers()))">
            <UiIcon :icon="transfer.paused ? Play : Pause" :size="14" />
            {{ transfer.paused ? t("transfer.resumeAll") : t("transfer.pauseAll") }}
          </UiButton>
          <UiButton variant="danger" :disabled="!transfer.activeCount && !transfer.jobs.some((item) => item.status === 'pending')" @click="run(() => sftpApi.CancelAllTransfers())">
            {{ t("transfer.cancelAll") }}
          </UiButton>
        </div>
      </div>
      <div class="tabs">
        <button v-for="item in tabs" :key="item.id" type="button" :class="{ active: tab === item.id }" @click="tab = item.id">
          <span>{{ item.label }}</span>
          <em>{{ countOf(item.id) }}</em>
        </button>
      </div>
      <div class="filters">
        <UiSelect v-model="hostId" :options="hostOptions" />
        <UiSelect v-model="direction" :options="directionOptions" />
        <label class="search">
          <UiIcon :icon="Search" :size="14" />
          <UiInput v-model="keyword" :placeholder="t('transfer.search')" />
        </label>
        <button type="button" class="clear" @click="run(() => sftpApi.ClearTransferRecords())">
          <UiIcon :icon="Trash2" :size="14" />
          {{ t("transfer.clear") }}
        </button>
      </div>
      <div class="body">
      <div v-if="!shown.length" class="empty">{{ t("transfer.empty") }}</div>
      <div v-else class="list">
        <article v-for="item in shown" :key="item.id">
          <div class="main">
            <strong>{{ item.name }}</strong>
            <span>{{ item.host_name }} · {{ directionText(item.direction) }} · {{ statusText(item) }}</span>
            <div v-if="showBar(item)" class="progress">
              <span class="bar" aria-hidden="true"><i :style="{ width: `${jobPercent(item)}%` }" /></span>
              <em>{{ jobPercent(item) }}%</em>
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
            <UiButton
              v-if="item.status === 'pending' || item.status === 'running' || item.status === 'paused' || item.status === 'waiting' || item.status === 'conflict'"
              icon
              :title="t('transfer.cancel')"
              @click="run(() => sftpApi.CancelTransfer(item.id))"
            >
              <UiIcon :icon="X" :size="14" />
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
  position: absolute;
  inset: 0;
  z-index: 50;
  display: grid;
  place-items: center;
  background: rgba(28, 28, 30, 0.18);
}
.dialog {
  width: min(880px, calc(100% - 48px));
  height: min(620px, calc(100% - 48px));
  display: flex;
  flex-direction: column;
  gap: 14px;
  padding: 18px 18px 16px;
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
.title {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}
.title-icon {
  width: 32px;
  height: 32px;
  display: grid;
  place-items: center;
  border-radius: 8px;
  background: var(--bg-muted);
  color: var(--accent);
  flex-shrink: 0;
}
.title strong {
  display: block;
  color: var(--text);
  font-size: 16px;
  line-height: 1.2;
}
.title p {
  margin: 2px 0 0;
  color: var(--text-muted);
  font-size: 12px;
  line-height: 1.3;
}
.icon-btn,
.clear {
  border: 0;
  background: transparent;
  color: var(--text-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 4px;
  height: 32px;
  padding: 0 8px;
  border-radius: 8px;
  white-space: nowrap;
}
.icon-btn {
  width: 32px;
  padding: 0;
}
.icon-btn:hover,
.clear:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 44px;
  padding: 6px 8px 6px 12px;
  border-radius: 12px;
  background: var(--bg-muted);
  color: var(--text-muted);
  font-size: 13px;
}
.banner-actions {
  display: flex;
  gap: 8px;
}
.banner-actions :deep(.ui-btn) {
  min-height: 32px;
  height: 32px;
  padding: 0 10px;
  font-size: 12px;
}
.tabs {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 4px;
  padding: 4px;
  border-radius: 12px;
  background: var(--bg-muted);
}
.tabs button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 0;
  height: 32px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  border-radius: 8px;
  padding: 0 8px;
  font-size: 13px;
}
.tabs button span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.tabs button em {
  font-style: normal;
  color: inherit;
  opacity: 0.72;
}
.tabs button.active {
  background: var(--bg-elevated);
  color: var(--text);
  box-shadow: var(--card-shadow);
}
.filters {
  display: flex;
  align-items: center;
  gap: 8px;
}
.filters :deep(.ui-select) {
  width: 168px;
  flex: 0 0 168px;
}
.filters :deep(.ui-select-trigger) {
  min-height: 32px;
  height: 32px;
  padding: 0 10px;
  border-radius: 8px;
  background: var(--bg-elevated);
}
.search {
  flex: 1;
  min-width: 0;
  height: 32px;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg-elevated);
  color: var(--text-muted);
}
.search :deep(.ui-input) {
  height: 30px;
  border: 0;
  background: transparent;
  box-shadow: none;
  padding: 0;
}
.body {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-radius: 12px;
  background: var(--bg);
  overflow: hidden;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 8px;
}
.list article {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-radius: 10px;
  background: var(--bg-elevated);
}
.main {
  min-width: 0;
  display: grid;
  gap: 2px;
}
.main strong,
.main span {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.main span,
.empty {
  color: var(--text-muted);
  font-size: 12px;
}
.main .error {
  color: var(--danger);
}
.progress {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  overflow: visible;
  white-space: normal;
}
.progress .bar {
  flex: 1;
  min-width: 72px;
  height: 4px;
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
.progress em {
  flex: none;
  font-style: normal;
  color: var(--text-muted);
  font-size: 12px;
}
.row-actions {
  display: flex;
  gap: 6px;
}
.empty {
  flex: 1;
  display: grid;
  place-items: center;
  min-height: 0;
  font-size: 14px;
  color: var(--text-muted);
}
</style>
