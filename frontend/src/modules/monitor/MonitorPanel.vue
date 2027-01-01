<script setup lang="ts">
import { computed } from "vue";
import { ArrowLeft, Download, Pause, Play, Settings, Trash2, Wrench, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import Sparkline from "./Sparkline.vue";
import { diskPercent, fieldSeries, formatBytes, formatRate, historyOf, lastValue, netPair, pct, rateSeries, sampleLoad } from "./monitorFormat";

const props = defineProps({
  panel: { type: Object, required: true },
  view: { type: Object, default: null },
  hostName: { type: String, default: "" },
  installing: { type: Boolean, default: false },
  installStatus: { type: String, default: "" },
  busy: { type: Boolean, default: false },
  busyText: { type: String, default: "" },
});
const emit = defineEmits(["close", "back", "install", "manual-install", "toggle-telemetry", "reset-telemetry", "upgrade", "uninstall", "config", "export"]);
const { t } = useI18n();

const agent = computed(() => props.view?.agent || {});
const snapshot = computed(() => props.view?.snapshot || {});
const history = computed(() => historyOf(props.view));
const statusText = computed(() => {
  if (props.busy && props.busyText) {
    return props.busyText;
  }
  const status = String(agent.value?.status || "missing");
  if (agent.value?.telemetry_enabled === false && agent.value?.running) {
    return `${t("monitor.status.running")} / ${t("monitor.telemetryPaused")}`;
  }
  return t(`monitor.status.${status}`, status);
});
const telemetryPaused = computed(() => agent.value?.telemetry_enabled === false);
const disks = computed(() => (Array.isArray(snapshot.value?.disks) ? snapshot.value.disks : []));
const containers = computed(() => (Array.isArray(props.view?.containers) ? props.view.containers : []));
const processes = computed(() => (Array.isArray(props.view?.processes) ? props.view.processes : []));
const installText = computed(() => {
  // 1. 安装进行中、成功、失败都用文字提示
  // 2. 没有安装过程时不占标题栏
  if (props.installStatus === "installing" || props.installing) {
    return t("monitor.installing");
  }
  if (props.installStatus === "success") {
    return t("monitor.installDone");
  }
  if (props.installStatus === "error") {
    return t("monitor.installFailed");
  }
  return "";
});
const showAgentOps = computed(() => {
  return Boolean(installText.value) || (agent.value.status === "missing" && props.panel.host_id !== "local") || Boolean(agent.value.need_upgrade) || Boolean(agent.value.installed);
});

const tiles = computed(() => {
  // 1. 百分比和负载直接取历史序列
  // 2. 网络、磁盘 IO 用累计值换算速率
  // 3. 当前值优先用最新快照，速率用最近一段历史
  const hist = history.value;
  const host = snapshot.value?.host || {};
  const netRecv = rateSeries(hist, "net_recv");
  const netSent = rateSeries(hist, "net_sent");
  const diskRead = rateSeries(hist, "disk_read");
  const diskWrite = rateSeries(hist, "disk_write");
  return [
    { key: "cpu", label: "CPU", value: pct(host.cpu_percent), series: fieldSeries(hist, "cpu_percent"), color: "#3b6fd8" },
    { key: "mem", label: t("monitor.memory"), value: pct(host.mem_percent), series: fieldSeries(hist, "mem_percent"), color: "#2f9e6b" },
    { key: "load", label: t("monitor.load"), value: Number(host.load1 || 0).toFixed(2), series: fieldSeries(hist, "load1"), color: "#c47b17" },
    { key: "disk", label: t("monitor.disk"), value: pct(diskPercent(props.view)), series: fieldSeries(hist, "disk_used_percent"), color: "#7a5af8" },
    { key: "netRecv", label: t("monitor.netRecv"), value: formatRate(lastValue(netRecv)), series: netRecv, color: "#0f8aa8" },
    { key: "netSent", label: t("monitor.netSent"), value: formatRate(lastValue(netSent)), series: netSent, color: "#d9486f" },
    { key: "diskRead", label: t("monitor.diskRead"), value: formatRate(lastValue(diskRead)), series: diskRead, color: "#5b7c99" },
    { key: "diskWrite", label: t("monitor.diskWrite"), value: formatRate(lastValue(diskWrite)), series: diskWrite, color: "#8a6a3d" },
  ];
});

function containerMem(row: any) {
  const used = Number(row?.mem_used || 0);
  const total = Number(row?.mem_total || 0);
  if (total > 0) {
    return `${formatBytes(used)} / ${formatBytes(total)}`;
  }
  return pct(row?.mem_percent);
}

/** 样本里的进程名带 pid 前缀，展示时拆开。 */
function processLabel(name: any) {
  const text = String(name || "");
  const idx = text.indexOf(":");
  if (idx > 0) {
    return `${text.slice(idx + 1)} · ${text.slice(0, idx)}`;
  }
  return text;
}
</script>

<template>
  <!-- 详情铺满：顶栏、指标条、磁盘/容器/进程表格都按文件管理页的平铺列表来排 -->
  <article class="detail">
    <header>
      <div class="title">
        <button class="back" type="button" :title="t('monitor.hosts')" @click="emit('back')">
          <UiIcon :icon="ArrowLeft" :size="16" />
        </button>
        <strong>{{ hostName || panel.host_id }}</strong>
        <span class="status" :class="agent.status">{{ statusText }}</span>
      </div>
      <div class="actions">
        <span v-if="!busy && installText" class="install-text" :class="installStatus || (installing ? 'installing' : '')">{{ installText }}</span>
        <button v-if="agent.status === 'missing' && panel.host_id !== 'local' && !installing" class="icon-btn" type="button" :disabled="busy" :title="t('monitor.install')" :aria-label="t('monitor.install')" @click="emit('install')"><UiIcon :icon="Download" :size="15" /></button>
        <button v-if="installStatus === 'error'" class="icon-btn" type="button" :disabled="busy" :title="t('monitor.manualInstall')" :aria-label="t('monitor.manualInstall')" @click="emit('manual-install')"><UiIcon :icon="Wrench" :size="15" /></button>
        <button v-if="agent.installed && !installing" class="icon-btn" type="button" :disabled="busy" :title="agent.telemetry_enabled === false ? t('monitor.start') : t('monitor.stop')" :aria-label="agent.telemetry_enabled === false ? t('monitor.start') : t('monitor.stop')" @click="emit('toggle-telemetry')"><UiIcon :icon="agent.telemetry_enabled === false ? Play : Pause" :size="15" /></button>
        <button v-if="agent.installed && !installing" class="icon-btn" type="button" :disabled="busy" :title="t('monitor.resetTelemetry')" :aria-label="t('monitor.resetTelemetry')" @click="emit('reset-telemetry')">↻</button>
        <button v-if="agent.need_upgrade && !installing" class="icon-btn" type="button" :disabled="busy" :title="t('monitor.upgrade')" :aria-label="t('monitor.upgrade')" @click="emit('upgrade')"><UiIcon :icon="Wrench" :size="15" /></button>
        <button v-if="agent.installed && !installing" class="icon-btn" type="button" :disabled="busy" :title="t('monitor.uninstall')" :aria-label="t('monitor.uninstall')" @click="emit('uninstall')"><UiIcon :icon="Trash2" :size="15" /></button>
        <button class="icon-btn" type="button" :disabled="busy" :title="t('monitor.exportHost')" :aria-label="t('monitor.exportHost')" @click="emit('export')"><UiIcon :icon="Download" :size="15" /></button>
        <button class="icon-btn" type="button" :disabled="busy" :title="t('monitor.config')" :aria-label="t('monitor.config')" @click="emit('config')">
          <UiIcon :icon="Settings" :size="15" />
        </button>
        <button class="icon-btn" type="button" :title="t('tab.close')" @click="emit('close')">
          <UiIcon :icon="X" :size="14" />
        </button>
      </div>
    </header>
    <p v-if="view?.error" class="error">{{ view.error }}</p>
    <div v-if="busy" class="busy-mask">
      <!-- 转圈和文案收成一组，放在详情区正中 -->
      <div class="busy-inner">
        <span class="spinner" />
        <span>{{ busyText || t("monitor.refreshing") }}</span>
      </div>
    </div>
    <div v-else-if="telemetryPaused" class="telemetry-paused">{{ t("monitor.telemetryPaused") }}</div>
    <template v-else>
    <div class="tiles">
      <section v-for="item in tiles" :key="item.key" class="tile">
        <div class="tile-head">
          <span>{{ item.label }}</span>
          <strong>{{ item.value }}</strong>
        </div>
        <Sparkline :values="item.series" :color="item.color" />
      </section>
    </div>
    <div class="tables">
      <section class="block">
        <h4>{{ t("monitor.disks") }}</h4>
        <div class="table-wrap">
          <table v-if="disks.length">
            <thead><tr><th>{{ t("monitor.mount") }}</th><th>{{ t("monitor.used") }}</th><th>{{ t("monitor.available") }}</th></tr></thead>
            <tbody>
              <tr v-for="item in disks" :key="item.mount">
                <td>{{ item.mount }}</td>
                <td>{{ pct(item.used_percent) }} · {{ formatBytes(item.used) }}</td>
                <td>{{ formatBytes(item.available) }}</td>
              </tr>
            </tbody>
          </table>
          <p v-else class="muted">{{ t("monitor.emptyDisk") }}</p>
        </div>
      </section>
      <div class="pair">
        <section class="block grow">
          <h4>{{ t("monitor.docker") }}</h4>
          <div class="table-wrap">
            <table v-if="containers.length">
              <thead>
                <tr>
                  <th>{{ t("monitor.container") }}</th>
                  <th>CPU</th>
                  <th>{{ t("monitor.memory") }}</th>
                  <th>{{ t("monitor.load") }}</th>
                  <th>{{ t("monitor.netIO") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in containers" :key="item.name">
                  <td>{{ item.name }}</td>
                  <td>{{ pct(item.cpu_percent) }}</td>
                  <td>{{ containerMem(item) }}</td>
                  <td>{{ sampleLoad(item) }}</td>
                  <td>{{ netPair(item.net_recv, item.net_sent) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-else class="muted">{{ snapshot?.docker_error || t("monitor.emptyDocker") }}</p>
          </div>
        </section>
        <section class="block grow">
          <h4>{{ t("monitor.processes") }}</h4>
          <div class="table-wrap">
            <table v-if="processes.length">
              <thead>
                <tr>
                  <th>{{ t("monitor.process") }}</th>
                  <th>CPU</th>
                  <th>{{ t("monitor.memory") }}</th>
                  <th>{{ t("monitor.load") }}</th>
                  <th>{{ t("monitor.netIO") }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in processes" :key="item.name">
                  <td>{{ processLabel(item.name) }}</td>
                  <td>{{ pct(item.cpu_percent) }}</td>
                  <td>{{ pct(item.mem_percent) }}</td>
                  <td>{{ sampleLoad(item) }}</td>
                  <td>{{ netPair(item.net_recv, item.net_sent) }}</td>
                </tr>
              </tbody>
            </table>
            <p v-else class="muted">{{ t("monitor.emptyProcess") }}</p>
          </div>
        </section>
      </div>
    </div>
    </template>
  </article>
</template>

<style scoped lang="scss">
.detail {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--bg-elevated);
}
header,
.actions,
.title {
  display: flex;
  align-items: center;
  gap: 8px;
}
.title {
  min-width: 0;
}
.back {
  width: 28px;
  height: 28px;
  flex: none;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
  padding: 0;
}
.back:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.install-text {
  font-size: 12px;
  color: var(--text-muted);
}
.install-text.success {
  color: var(--success, #268a45);
}
.install-text.error {
  color: var(--danger);
}
header {
  justify-content: space-between;
  flex-shrink: 0;
  padding: 10px;
  border-bottom: 1px solid var(--border);
}
.actions {
  flex: none;
  flex-wrap: wrap;
  justify-content: flex-end;
}
.actions :deep(.ui-btn) {
  flex: none;
  width: auto;
  min-height: 28px;
  padding: 3px 8px;
  font-size: 12px;
}
.status {
  margin-left: 8px;
  color: var(--text-muted);
  font-size: 12px;
}
.status.running {
  color: var(--success, #268a45);
}
.icon-btn {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
}
.icon-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.tiles {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  flex-shrink: 0;
  border-bottom: 1px solid var(--border);
}
.tile {
  min-width: 0;
  padding: 8px 10px 6px;
  border-right: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
}
.tile:nth-child(4n) {
  border-right: 0;
}
.tile:nth-child(n + 5) {
  border-bottom: 0;
}
.tile-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 4px;
}
.tile-head span {
  color: var(--text-muted);
  font-size: 11px;
}
.tile-head strong {
  font-size: 14px;
}
.tile :deep(.spark) {
  height: 22px;
}
.tables {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.block {
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  border-bottom: 1px solid var(--border);
}
.block.grow {
  flex: 1;
  border-bottom: 0;
}
.pair {
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.pair .block {
  border-bottom: 0;
  border-right: 1px solid var(--border);
}
.pair .block:last-child {
  border-right: 0;
}
.block h4 {
  margin: 0;
  padding: 8px 10px 6px;
  font-size: 12px;
  color: var(--text-muted);
  flex-shrink: 0;
}
.table-wrap {
  min-width: 0;
  min-height: 0;
  overflow: auto;
}
.block:not(.grow) .table-wrap {
  max-height: 180px;
}
.block.grow .table-wrap {
  flex: 1;
}
table {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  font-size: 13px;
}
th,
td {
  padding: 7px 8px;
  text-align: left;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
th {
  color: var(--text-muted);
  font-weight: 600;
  position: sticky;
  top: 0;
  background: var(--bg-elevated);
}
tbody tr:hover {
  background: var(--bg-hover);
}
.error,
.muted {
  margin: 0;
  padding: 8px 10px;
  font-size: 12px;
}
.busy-mask,
.telemetry-paused {
  flex: 1;
  display: flex;
  align-items: center;
  justify-content: center;
  color: var(--text-muted);
  font-size: 14px;
  border-top: 1px solid var(--border);
}
.busy-inner {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}
.spinner {
  width: 14px;
  height: 14px;
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
.icon-btn:disabled {
  opacity: 0.45;
  cursor: default;
}
.error {
  color: var(--danger);
  flex-shrink: 0;
}
.muted {
  color: var(--text-muted);
}
@media (max-width: 800px) {
  .tiles {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .tile:nth-child(4n) {
    border-right: 1px solid var(--border);
  }
  .tile:nth-child(2n) {
    border-right: 0;
  }
  .tile:nth-child(n + 5) {
    border-bottom: 1px solid var(--border);
  }
  .tile:nth-child(n + 7) {
    border-bottom: 0;
  }
}
</style>
