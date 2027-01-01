<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Eye, Monitor, Plus, Search, Settings, Trash2, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { monitorApi } from "@/services/api";
import { confirmDialog, pickHost } from "@/services/dialog";
import { getPref, setPref } from "@/services/prefs";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";
import MonitorConfig from "./MonitorConfig.vue";
import MonitorInstall from "./MonitorInstall.vue";
import MonitorPanel from "./MonitorPanel.vue";
import Sparkline from "./Sparkline.vue";
import { diskPercent, fieldSeries, formatRate, historyOf, lastValue, pct, rateSeries } from "./monitorFormat";

const { t } = useI18n();
const hosts = useHostsStore();
const win = useWindowStore();
const panels = ref<any[]>(readPanels());
const views = ref<Record<string, any>>({});
const keyword = ref("");
const interval = ref(5);
const rangeMin = ref(30);
const collecting = ref(false);
const loading = ref(false);
const selectedId = ref("");
const configPanel = ref<any>(null);
const installing = ref<Record<string, boolean>>({});
const installStatus = ref<Record<string, string>>({});
const installPanel = ref<any>(null);
let timer: number | null = null;
let refreshing = false;

const overview = computed(() => {
  // 1. 运行中按 Agent.running 统计，避免可升级状态把运行中盖掉
  // 2. 未安装、已停止仍按展示状态计数
  let running = 0;
  let missing = 0;
  let stopped = 0;
  for (const panel of panels.value) {
    const agent = views.value[panel.id]?.agent || {};
    if (agent.running) {
      running += 1;
    }
    if ((agent.status || "missing") === "missing") {
      missing += 1;
    }
    if (agent.installed && !agent.running) {
      stopped += 1;
    }
  }
  return { total: panels.value.length, running, missing, stopped };
});

const shown = computed(() => {
  const text = keyword.value.trim().toLowerCase();
  return panels.value.filter((item) => {
    if (!text) {
      return true;
    }
    return hostName(item.host_id).toLowerCase().includes(text);
  });
});

const selectedPanel = computed(() => panels.value.find((item) => item.id === selectedId.value) || null);

const shownRows = computed(() => shown.value.map((panel) => ({ panel, metrics: rowMetrics(panel) })));

function readPanels() {
  try {
    const list = JSON.parse(getPref("uterm.monitor.panels") || "[]");
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
}

function savePanels() {
  void setPref("uterm.monitor.panels", JSON.stringify(panels.value));
}

function hostName(hostId: string) {
  if (!hostId || hostId === "local") {
    return t("monitor.local");
  }
  return hosts.hosts.find((item) => item.id === hostId)?.name || hostId;
}

function panelKey(panel: any) {
  return String(panel?.id || "");
}

function hostView(panel: any) {
  return views.value[panelKey(panel)] || {};
}

function hostStatus(panel: any) {
  if (installing.value[panelKey(panel)]) {
    return t("monitor.installing");
  }
  const status = String(hostView(panel)?.agent?.status || "missing");
  return t(`monitor.status.${status}`);
}

function rowMetrics(panel: any) {
  // 1. 取出该主机历史和最新快照
  // 2. CPU、内存、磁盘用百分比序列
  // 3. 网络用收发速率序列，当前值取最近一段
  const view = hostView(panel);
  const hist = historyOf(view);
  const host = view?.snapshot?.host || {};
  const netRecv = rateSeries(hist, "net_recv");
  const netSent = rateSeries(hist, "net_sent");
  return {
    cpu: pct(host.cpu_percent),
    cpuSeries: fieldSeries(hist, "cpu_percent"),
    mem: pct(host.mem_percent),
    memSeries: fieldSeries(hist, "mem_percent"),
    load: Number(host.load1 || 0).toFixed(2),
    loadSeries: fieldSeries(hist, "load1"),
    disk: pct(diskPercent(view)),
    diskSeries: fieldSeries(hist, "disk_used_percent"),
    net: `${formatRate(lastValue(netRecv))} / ${formatRate(lastValue(netSent))}`,
    netSeries: netRecv.map((value, idx) => value + Number(netSent[idx] || 0)),
  };
}

async function refreshViews() {
  // 1. 上一轮尚未结束时跳过，避免同一主机并发探测
  // 2. 逐个面板拉取最新状态和曲线
  // 3. 失败时写入面板错误，不中断其它主机
  if (refreshing) {
    return;
  }
  refreshing = true;
  try {
    const next: Record<string, any> = { ...views.value };
    for (const panel of panels.value) {
      try {
        next[panelKey(panel)] = await monitorApi.Latest(panel.host_id, Number(rangeMin.value) || 30);
      } catch (err: any) {
        next[panelKey(panel)] = { error: err?.message || t("monitor.loadFailed"), agent: {}, snapshot: {}, history: [], containers: [], processes: [] };
      }
    }
    views.value = next;
  } finally {
    refreshing = false;
  }
}

async function addPanel(hostId: string) {
  // 1. 写入本地监控列表面板
  // 2. 立刻刷新列表数据
  panels.value = [...panels.value, { id: crypto.randomUUID().replace(/-/g, ""), host_id: hostId || "local", mode: "detail" }];
  savePanels();
  await refreshViews();
}

async function addRemote() {
  const hostId = await pickHost(t("monitor.pickHost"));
  if (hostId) {
    await addPanel(hostId);
  }
}

async function closePanel(panel: any) {
  // 1. 确认后再从监控列表移除
  // 2. 若正在看该主机详情，回到列表
  if (!panel?.id) {
    return;
  }
  if (!(await confirmDialog(t("monitor.remove"), t("monitor.removeConfirm", { name: hostName(panel.host_id) }), true))) {
    return;
  }
  panels.value = panels.value.filter((item) => item.id !== panel.id);
  savePanels();
  if (selectedId.value === panel.id) {
    selectedId.value = "";
  }
}

async function startCollect() {
  // 1. 收集看板上的主机 ID
  // 2. 按间隔开始采集和同步
  const ids = [...new Set(panels.value.map((item) => item.host_id))];
  if (ids.length === 0) {
    win.showToast(t("monitor.needPanel"));
    return;
  }
  loading.value = true;
  try {
    await monitorApi.StartMonitor(ids, Number(interval.value) || 5);
    collecting.value = true;
    await refreshViews();
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.startFailed"));
  } finally {
    loading.value = false;
  }
}

async function stopCollect() {
  await monitorApi.StopCollect();
  collecting.value = false;
}

async function exportCsv(hostIds?: any) {
  // 1. 详情导出只带当前主机，列表导出带看板上全部主机
  // 2. 按当前时间范围写出 CSV
  const ids = Array.isArray(hostIds) && hostIds.length ? hostIds : [...new Set(panels.value.map((item) => item.host_id))];
  try {
    const path = await monitorApi.ExportCSV({ host_ids: ids, minutes: Number(rangeMin.value) || 30 });
    if (path) {
      win.showToast(t("monitor.exported"));
    }
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.exportFailed"));
  }
}

/** 导出当前详情主机的监控样本。 */
async function exportHost(panel: any) {
  const hostId = String(panel?.host_id || "");
  if (!hostId) {
    return;
  }
  await exportCsv([hostId]);
}

function openInstall(panel: any) {
  installPanel.value = panel;
}

function closeInstall() {
  installPanel.value = null;
}

async function onInstallVerified() {
  await refreshViews();
}

async function upgrade(panel: any) {
  try {
    await monitorApi.UpgradeAgent(panel.host_id);
    await refreshViews();
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.upgradeFailed"));
  }
}

async function uninstall(panel: any) {
  const ok = await confirmDialog(t("monitor.uninstall"), t("monitor.uninstallConfirm"), true);
  if (!ok) {
    return;
  }
  const keep = await confirmDialog(t("monitor.keepData"), t("monitor.keepDataConfirm"));
  try {
    await monitorApi.UninstallAgent(panel.host_id, Boolean(keep));
    await refreshViews();
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.uninstallFailed"));
  }
}

onMounted(async () => {
  await hosts.load("");
  await refreshViews();
  timer = window.setInterval(() => {
    void refreshViews();
  }, 5000);
});

onUnmounted(() => {
  if (timer) {
    window.clearInterval(timer);
  }
});
</script>

<template>
  <!-- 监控工作台：主机用列表展示状态和资源波动，详情铺满页面 -->
  <section class="monitor">
    <header v-if="!selectedId" class="toolbar">
      <div class="search">
        <UiIcon :icon="Search" :size="15" />
        <UiInput v-model="keyword" :placeholder="t('monitor.search')" />
      </div>
      <UiButton icon :title="t('monitor.addLocal')" @click="addPanel('local')">
        <UiIcon :icon="Monitor" :size="16" />
      </UiButton>
      <UiButton icon :title="t('monitor.addHost')" @click="addRemote">
        <UiIcon :icon="Plus" :size="16" />
      </UiButton>
      <label>
        {{ t("monitor.interval") }}
        <UiInput v-model="interval" />
      </label>
      <label>
        {{ t("monitor.range") }}
        <UiInput v-model="rangeMin" />
      </label>
      <UiButton v-if="!collecting" variant="primary" :disabled="loading" @click="startCollect">{{ t("monitor.start") }}</UiButton>
      <UiButton v-else @click="stopCollect">{{ t("monitor.stop") }}</UiButton>
      <UiButton @click="exportCsv">{{ t("monitor.export") }}</UiButton>
    </header>
    <p v-if="panels.length === 0" class="empty">{{ t("monitor.empty") }}</p>
    <div v-else-if="!selectedId" class="overview">
      <div class="overview-card"><span>{{ t("monitor.totalHosts") }}</span><strong>{{ overview.total }}</strong></div>
      <div class="overview-card running"><span>{{ t("monitor.runningAgents") }}</span><strong>{{ overview.running }}</strong></div>
      <div class="overview-card warning"><span>{{ t("monitor.needInstall") }}</span><strong>{{ overview.missing }}</strong></div>
      <div class="overview-card"><span>{{ t("monitor.stoppedAgents") }}</span><strong>{{ overview.stopped }}</strong></div>
    </div>
    <div v-if="!selectedId && panels.length > 0" class="list">
      <table>
        <thead>
          <tr>
            <th>{{ t("monitor.host") }}</th>
            <th>{{ t("monitor.agent") }}</th>
            <th>CPU</th>
            <th>{{ t("monitor.memory") }}</th>
            <th>{{ t("monitor.load") }}</th>
            <th>{{ t("monitor.disk") }}</th>
            <th>{{ t("monitor.network") }}</th>
            <th class="actions">{{ t("monitor.actions") }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in shownRows" :key="item.panel.id" @click="selectedId = item.panel.id">
            <td class="host"><strong>{{ hostName(item.panel.host_id) }}</strong></td>
            <td>
              <span :class="['agent-status', views[item.panel.id]?.agent?.status]">{{ hostStatus(item.panel) }}</span>
            </td>
            <td class="metric">
              <strong>{{ item.metrics.cpu }}</strong>
              <Sparkline :values="item.metrics.cpuSeries" color="#3b6fd8" />
            </td>
            <td class="metric">
              <strong>{{ item.metrics.mem }}</strong>
              <Sparkline :values="item.metrics.memSeries" color="#2f9e6b" />
            </td>
            <td class="metric">
              <strong>{{ item.metrics.load }}</strong>
              <Sparkline :values="item.metrics.loadSeries" color="#c47b17" />
            </td>
            <td class="metric">
              <strong>{{ item.metrics.disk }}</strong>
              <Sparkline :values="item.metrics.diskSeries" color="#7a5af8" />
            </td>
            <td class="metric">
              <strong>{{ item.metrics.net }}</strong>
              <Sparkline :values="item.metrics.netSeries" color="#0f8aa8" />
            </td>
            <td class="actions" @click.stop>
              <div class="row-actions">
                <button type="button" :title="t('monitor.detail')" @click="selectedId = item.panel.id"><UiIcon :icon="Eye" :size="16" /></button>
                <button type="button" :title="t('monitor.config')" @click="configPanel = item.panel"><UiIcon :icon="Settings" :size="16" /></button>
                <button v-if="views[item.panel.id]?.agent?.status === 'missing' && item.panel.host_id !== 'local'" :disabled="installing[item.panel.id]" :title="t('monitor.install')" @click="openInstall(item.panel)">
                  {{ installing[item.panel.id] ? t("monitor.installing") : t("monitor.install") }}
                </button>
                <button v-if="views[item.panel.id]?.agent?.need_upgrade" :title="t('monitor.upgrade')" @click="upgrade(item.panel)">↑</button>
                <button v-if="views[item.panel.id]?.agent?.installed" :title="t('monitor.uninstall')" @click="uninstall(item.panel)"><UiIcon :icon="Trash2" :size="16" /></button>
                <button type="button" :title="t('monitor.remove')" @click="closePanel(item.panel)"><UiIcon :icon="X" :size="16" /></button>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-if="selectedPanel" class="detail-view">
      <MonitorPanel
        :panel="selectedPanel"
        :view="views[selectedId]"
        :installing="Boolean(installing[selectedId])"
        :install-status="installStatus[selectedId] || ''"
        :host-name="hostName(selectedPanel.host_id)"
        @close="selectedId = ''"
        @back="selectedId = ''"
        @install="openInstall(selectedPanel)"
        @upgrade="upgrade(selectedPanel)"
        @uninstall="uninstall(selectedPanel)"
        @config="configPanel = selectedPanel"
        @export="exportHost(selectedPanel)"
      />
    </div>
    <MonitorConfig
      v-if="configPanel"
      :host-id="configPanel.host_id"
      :host-name="hostName(configPanel.host_id)"
      @close="configPanel = null"
      @saved="refreshViews"
    />
    <MonitorInstall
      v-if="installPanel"
      :host-id="installPanel.host_id"
      :host-name="hostName(installPanel.host_id)"
      @close="closeInstall"
      @verified="onInstallVerified"
    />
  </section>
</template>

<style scoped lang="scss">
.monitor {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--bg-elevated);
}
.toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
  padding: 10px 10px 8px;
  flex-shrink: 0;
}
.toolbar label {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-muted);
}
.toolbar :deep(.ui-input) {
  width: 64px;
}
.search {
  flex: 1;
  min-width: 180px;
  height: 32px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 8px;
  color: var(--text-muted);
  border: 1px solid var(--border);
}
.search :deep(.ui-input) {
  width: 100%;
  border: 0;
  background: transparent;
  box-shadow: none;
  padding-left: 0;
  height: 32px;
}
.overview {
  display: grid;
  grid-template-columns: repeat(4, minmax(120px, 1fr));
  flex-shrink: 0;
  border-top: 1px solid var(--border);
  border-bottom: 1px solid var(--border);
}
.overview-card {
  padding: 8px 10px;
  border-right: 1px solid var(--border);
}
.overview-card:last-child {
  border-right: 0;
}
.overview-card span {
  display: block;
  color: var(--text-muted);
  font-size: 12px;
}
.overview-card strong {
  display: block;
  margin-top: 2px;
  font-size: 16px;
}
.overview-card.running strong {
  color: var(--success, #268a45);
}
.overview-card.warning strong {
  color: var(--warning, #b7791f);
}
.list {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: auto;
}
.list table {
  width: 100%;
  min-width: 860px;
  border-collapse: separate;
  border-spacing: 0;
  font-size: 13px;
}
.list th,
.list td {
  padding: 7px 8px;
  text-align: left;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
  vertical-align: middle;
}
.list th {
  position: sticky;
  top: 0;
  z-index: 1;
  color: var(--text-muted);
  font-weight: 600;
  background: var(--bg-elevated);
}
.list th.actions,
.list td.actions {
  position: sticky;
  right: 0;
  z-index: 2;
  background: var(--bg-elevated);
  box-shadow: -8px 0 8px -8px rgba(28, 28, 30, 0.16);
}
.list th.actions {
  z-index: 3;
}
.list tbody tr:hover td.actions {
  background: var(--bg-hover);
}
.list tbody tr {
  cursor: pointer;
}
.list tbody tr:hover {
  background: var(--bg-hover);
}
.host strong,
.metric strong {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.host p {
  margin: 3px 0 0;
  color: var(--text-muted);
  font-size: 12px;
}
.agent-status {
  font-size: 12px;
  color: var(--text-muted);
}
.agent-status.running {
  color: var(--success, #268a45);
}
.metric {
  min-width: 0;
}
.metric strong {
  font-size: 12px;
  font-weight: 600;
  margin-bottom: 2px;
}
.row-actions {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  gap: 2px;
}
.row-actions button {
  border: 0;
  background: transparent;
  color: var(--text-muted);
  border-radius: 8px;
  padding: 7px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  cursor: pointer;
  font-size: 12px;
  white-space: nowrap;
}
.row-actions button:hover {
  color: var(--text);
  background: var(--bg-hover);
}
.detail-view {
  width: 100%;
  flex: 1;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.detail-view :deep(.detail) {
  flex: 1;
  min-height: 0;
  height: auto;
}
.empty {
  flex: 1;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: var(--text-muted);
}
@media (max-width: 900px) {
  .overview {
    grid-template-columns: repeat(2, minmax(120px, 1fr));
  }
  .overview-card:nth-child(2n) {
    border-right: 0;
  }
  .overview-card:nth-child(-n + 2) {
    border-bottom: 1px solid var(--border);
  }
}
</style>
