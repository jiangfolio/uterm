<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Eye, Download, Pause, Play, Plus, Search, Settings, Trash2, Wrench, X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import { monitorApi } from "@/services/api";
import { confirmDialog, pickHost, promptDialog } from "@/services/dialog";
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
const workspaces = ref<any[]>(readWorkspaces(panels.value));
const activeWorkspaceId = ref(String(getPref("uterm.monitor.activeWorkspace") || workspaces.value[0]?.id || ""));
const views = ref<Record<string, any>>({});
const keyword = ref("");
const interval = ref(5);
const rangeMin = ref(30);
const intervalOptions = [2, 5, 10, 15, 30, 60].map((value) => ({ value, label: String(value) }));
const rangeOptions = [5, 15, 30, 60, 120, 360].map((value) => ({ value, label: String(value) }));
const collecting = ref(false);
const loading = ref(false);
const exporting = ref(false);
const toolbarAction = ref("");
const selectedId = ref("");
const configPanel = ref<any>(null);
const installing = ref<Record<string, boolean>>({});
const installStatus = ref<Record<string, string>>({});
const installError = ref<Record<string, string>>({});
const acting = ref<Record<string, string>>({});
const installPanel = ref<any>(null);
const panelMenu = ref<any>(null);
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
	const current = workspaces.value.find((item) => item.id === activeWorkspaceId.value);
	if (current) current.hosts = panels.value;
	void setPref("uterm.monitor.workspaces", JSON.stringify(workspaces.value));
	void setPref("uterm.monitor.panels", JSON.stringify(panels.value));
}

function readWorkspaces(legacy: any[]) {
	try {
		const saved = JSON.parse(getPref("uterm.monitor.workspaces") || "null");
		if (Array.isArray(saved) && saved.length) return saved;
	} catch {}
  return [{ id: crypto.randomUUID().replace(/-/g, ""), name: t("monitor.unnamedPanel"), hosts: legacy }];
}

function switchWorkspace(item: any) {
	if (!item || item.id === activeWorkspaceId.value) return;
	const current = workspaces.value.find((entry) => entry.id === activeWorkspaceId.value);
	if (current) current.hosts = panels.value;
	activeWorkspaceId.value = item.id;
	panels.value = Array.isArray(item.hosts) ? item.hosts : [];
	selectedId.value = "";
	keyword.value = "";
	void setPref("uterm.monitor.activeWorkspace", item.id);
	void refreshViewsWithBusy();
}

function createWorkspace() {
  const item = { id: crypto.randomUUID().replace(/-/g, ""), name: t("monitor.unnamedPanel"), hosts: [] as any[] };
	workspaces.value = [...workspaces.value, item];
	savePanels();
	switchWorkspace(item);
}

function openPanelMenu(event: MouseEvent, item: any) {
  panelMenu.value = { x: event.clientX, y: event.clientY, item };
}

async function renameWorkspace(item: any) {
  panelMenu.value = null;
  const name = await promptDialog(t("monitor.renamePanel"), item.name);
  if (name && String(name).trim()) { item.name = String(name).trim(); savePanels(); }
}

async function deleteWorkspace(item: any) {
  panelMenu.value = null;
  if (workspaces.value.length <= 1) return;
  if (!(await confirmDialog(t("monitor.deletePanel"), t("monitor.deletePanelConfirm", { name: item.name }), true))) return;
  workspaces.value = workspaces.value.filter((entry) => entry.id !== item.id);
  if (item.id === activeWorkspaceId.value) switchWorkspace(workspaces.value[0]);
  savePanels();
}

async function addHostToWorkspace() {
	await addRemote();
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

function sleep(ms: number) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

function panelBusy(panel: any) {
  const key = panelKey(panel);
  return Boolean(installing.value[key] || acting.value[key]);
}

function busyText(panel: any) {
  const key = panelKey(panel);
  if (installing.value[key] || installStatus.value[key] === "installing") {
    return t("monitor.installing");
  }
  const action = acting.value[key];
  return action ? t(`monitor.${action}`) : "";
}

function viewHasTelemetry(view: any) {
  return Boolean(view?.snapshot?.collected_at) || (Array.isArray(view?.history) && view.history.length > 0);
}

function listBusy() {
  return loading.value || exporting.value;
}

function listBusyText() {
  if (exporting.value) {
    return t("monitor.exporting");
  }
  if (toolbarAction.value) {
    return t(`monitor.${toolbarAction.value}`);
  }
  return t("monitor.refreshing");
}

async function refreshViewsWithBusy() {
  // 1. 切换面板、改时间范围这类列表级刷新，先进入加载态
  // 2. 强制拉一次最新数据
  // 3. 无论成败都关掉加载态
  loading.value = true;
  toolbarAction.value = "refreshing";
  try {
    await refreshViews(true);
  } finally {
    loading.value = false;
    toolbarAction.value = "";
  }
}

function hostStatus(panel: any) {
  if (panelBusy(panel)) {
    return busyText(panel) || t("monitor.installing");
  }
  const agent = hostView(panel)?.agent || {};
  if (agent.running && agent.telemetry_enabled === false) return `${t("monitor.status.running")} / ${t("monitor.telemetryPaused")}`;
  const status = String(agent.status || "missing");
  return t(`monitor.status.${status}`);
}

function rowMetrics(panel: any) {
  // 1. 取出该主机历史和最新快照
  // 2. CPU、内存、磁盘用百分比序列
  // 3. 网络用收发速率序列，当前值取最近一段
  const view = hostView(panel);
  if (view?.agent?.telemetry_enabled === false) {
    return { cpu: "", cpuSeries: [], mem: "", memSeries: [], load: "", loadSeries: [], disk: "", diskSeries: [], net: "", netSeries: [] };
  }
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

async function runPanelAction(panel: any, action: string, work: () => Promise<void>) {
  // 1. 同一主机同时只跑一项操作，避免连点
  // 2. 先打上加载文案，再执行远端命令
  // 3. 结束后强制刷新面板数据
  const key = panelKey(panel);
  if (!key || panelBusy(panel)) {
    return;
  }
  acting.value = { ...acting.value, [key]: action };
  try {
    await work();
    await refreshViews(true);
  } finally {
    const next = { ...acting.value };
    delete next[key];
    acting.value = next;
  }
}

async function waitForTelemetry(panel: any) {
  // 1. 重置后样本库是空的，先立刻拉一次
  // 2. 最多等约 15 秒，直到出现新样本再结束加载态
  for (let i = 0; i < 15; i += 1) {
    await refreshViews(true);
    if (viewHasTelemetry(views.value[panelKey(panel)])) {
      return;
    }
    await sleep(1000);
  }
}

async function toggleTelemetry(panel: any) {
  const agent = hostView(panel)?.agent || {};
  if (!agent.installed) return;
  const action = agent.telemetry_enabled === false ? "resuming" : "pausing";
  await runPanelAction(panel, action, async () => {
    try {
      await monitorApi.SetTelemetry(panel.host_id, agent.telemetry_enabled === false);
    } catch (err: any) {
      win.showToast(err?.message || t("monitor.loadFailed"));
    }
  });
}

async function resetTelemetry(panel: any) {
  if (!(await confirmDialog(t("monitor.resetTelemetry"), t("monitor.resetTelemetryConfirm"), true))) return;
  await runPanelAction(panel, "resetting", async () => {
    try {
      await monitorApi.ResetTelemetry(panel.host_id);
      await waitForTelemetry(panel);
    } catch (err: any) {
      win.showToast(err?.message || t("monitor.loadFailed"));
    }
  });
}

async function refreshViews(force = false) {
  // 1. 普通轮询遇到进行中的刷新就跳过
  // 2. 操作结束后的强制刷新要等上一轮结束再拉
  // 3. 逐个面板拉取最新状态和曲线，失败只影响该主机
  if (refreshing) {
    if (!force) {
      return;
    }
    while (refreshing) {
      await sleep(50);
    }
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
  // 2. 立刻刷新列表数据，期间给出加载反馈
  panels.value = [...panels.value, { id: crypto.randomUUID().replace(/-/g, ""), host_id: hostId || "local", mode: "detail" }];
  savePanels();
  await refreshViewsWithBusy();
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
  toolbarAction.value = "starting";
  try {
    await monitorApi.StartMonitor(ids, Number(interval.value) || 5);
    collecting.value = true;
    await refreshViews(true);
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.startFailed"));
  } finally {
    loading.value = false;
    toolbarAction.value = "";
  }
}

async function stopCollect() {
  loading.value = true;
  toolbarAction.value = "stopping";
  try {
    await monitorApi.StopCollect();
    collecting.value = false;
    await refreshViews(true);
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.loadFailed"));
  } finally {
    loading.value = false;
    toolbarAction.value = "";
  }
}

async function exportCsv(hostIds?: any) {
  // 1. 详情导出只带当前主机，列表导出带看板上全部主机
  // 2. 按当前时间范围写出 CSV
  const ids = Array.isArray(hostIds) && hostIds.length ? hostIds : [...new Set(panels.value.map((item) => item.host_id))];
  exporting.value = true;
  try {
    const path = await monitorApi.ExportCSV({ host_ids: ids, minutes: Number(rangeMin.value) || 30 });
    if (path) {
      win.showToast(t("monitor.exported"));
    }
  } catch (err: any) {
    win.showToast(err?.message || t("monitor.exportFailed"));
  } finally {
    exporting.value = false;
  }
}

/** 导出当前详情主机的监控样本。 */
async function exportHost(panel: any) {
  const hostId = String(panel?.host_id || "");
  if (!hostId) {
    return;
  }
  await runPanelAction(panel, "exporting", async () => {
    await exportCsv([hostId]);
  });
}

function openInstall(panel: any) {
  installPanel.value = panel;
}

async function installAgent(panel: any) {
  const key = panelKey(panel);
  installing.value[key] = true;
  installStatus.value[key] = "installing";
  installError.value[key] = "";
  try {
    await monitorApi.InstallAgent(panel.host_id);
    installStatus.value[key] = "success";
    await refreshViews(true);
  } catch (err: any) {
    installStatus.value[key] = "error";
    installError.value[key] = err?.message || t("monitor.installFailed");
  } finally {
    installing.value[key] = false;
  }
}

function closeInstall() {
  installPanel.value = null;
}

async function onInstallVerified() {
  await refreshViewsWithBusy();
}

async function upgrade(panel: any) {
  await runPanelAction(panel, "upgrading", async () => {
    try {
      await monitorApi.UpgradeAgent(panel.host_id);
    } catch (err: any) {
      win.showToast(err?.message || t("monitor.upgradeFailed"));
    }
  });
}

async function uninstall(panel: any) {
  const ok = await confirmDialog(t("monitor.uninstall"), t("monitor.uninstallConfirm"), true);
  if (!ok) {
    return;
  }
  const keep = await confirmDialog(t("monitor.keepData"), t("monitor.keepDataConfirm"));
  await runPanelAction(panel, "uninstalling", async () => {
    try {
      await monitorApi.UninstallAgent(panel.host_id, Boolean(keep));
    } catch (err: any) {
      win.showToast(err?.message || t("monitor.uninstallFailed"));
    }
  });
}

watch(rangeMin, () => {
  // 时间范围一变就立刻按新窗口重拉曲线，避免等下一轮轮询
  if (panels.value.length === 0) {
    return;
  }
  void refreshViewsWithBusy();
});

onMounted(async () => {
  loading.value = true;
  toolbarAction.value = "refreshing";
  try {
    await hosts.load("");
    await refreshViews();
  } finally {
    loading.value = false;
    toolbarAction.value = "";
  }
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
    <aside class="workspace-sidebar">
      <div class="workspace-title">{{ t("monitor.panels") }}</div>
      <button v-for="item in workspaces" :key="item.id" type="button" :disabled="listBusy()" :class="['workspace-item', { active: item.id === activeWorkspaceId }]" @click="switchWorkspace(item)" @contextmenu.prevent="openPanelMenu($event, item)">
        <span>{{ item.name }}</span><small>{{ item.hosts?.length || 0 }}</small>
      </button>
      <button type="button" class="workspace-add" :disabled="listBusy()" @click="createWorkspace"><UiIcon :icon="Plus" :size="15" /> {{ t("monitor.newPanel") }}</button>
    </aside>
    <div v-if="panelMenu" class="workspace-menu" :style="{ left: `${panelMenu.x}px`, top: `${panelMenu.y}px` }" @mouseleave="panelMenu = null">
      <button type="button" @click="renameWorkspace(panelMenu.item)">{{ t("monitor.renamePanel") }}</button>
      <button type="button" class="danger" @click="deleteWorkspace(panelMenu.item)">{{ t("monitor.deletePanel") }}</button>
    </div>
    <header v-if="!selectedId" class="toolbar">
      <div class="search">
        <UiIcon :icon="Search" :size="15" />
        <UiInput v-model="keyword" :placeholder="t('monitor.search')" />
      </div>
      <UiButton icon :title="t('monitor.addHost')" :disabled="listBusy()" @click="addRemote">
        <UiIcon :icon="Plus" :size="16" />
      </UiButton>
      <label>
        {{ t("monitor.interval") }}
        <UiSelect v-model="interval" :options="intervalOptions" :disabled="listBusy()" />
      </label>
      <label>
        {{ t("monitor.range") }}
        <UiSelect v-model="rangeMin" :options="rangeOptions" :disabled="listBusy()" />
      </label>
      <UiButton v-if="!collecting" variant="primary" :disabled="listBusy()" @click="startCollect">{{ toolbarAction === "starting" ? t("monitor.starting") : t("monitor.start") }}</UiButton>
      <UiButton v-else :disabled="listBusy()" @click="stopCollect">{{ toolbarAction === "stopping" ? t("monitor.stopping") : t("monitor.stop") }}</UiButton>
      <UiButton :disabled="listBusy()" @click="exportCsv">{{ exporting ? t("monitor.exporting") : t("monitor.export") }}</UiButton>
    </header>
    <p v-if="panels.length === 0 && loading" class="empty">
      <span class="spinner" />
      <span>{{ t("monitor.refreshing") }}</span>
    </p>
    <p v-else-if="panels.length === 0" class="empty">{{ t("monitor.empty") }}</p>
    <div v-else-if="!selectedId" class="overview">
      <div class="overview-card"><span>{{ t("monitor.totalHosts") }}</span><strong>{{ overview.total }}</strong></div>
      <div class="overview-card running"><span>{{ t("monitor.runningAgents") }}</span><strong>{{ overview.running }}</strong></div>
      <div class="overview-card warning"><span>{{ t("monitor.needInstall") }}</span><strong>{{ overview.missing }}</strong></div>
      <div class="overview-card"><span>{{ t("monitor.stoppedAgents") }}</span><strong>{{ overview.stopped }}</strong></div>
    </div>
    <div v-if="!selectedId && panels.length > 0" class="list">
      <div v-if="listBusy()" class="list-loading">
        <span class="spinner" />
        <span>{{ listBusyText() }}</span>
      </div>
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
              <span :class="['agent-status', panelBusy(item.panel) ? 'busy' : views[item.panel.id]?.agent?.status]">
                <span v-if="panelBusy(item.panel)" class="spinner" />
                {{ hostStatus(item.panel) }}
              </span>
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
                <button type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.detail')" @click="selectedId = item.panel.id"><UiIcon :icon="Eye" :size="16" /></button>
                <button type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.config')" @click="configPanel = item.panel"><UiIcon :icon="Settings" :size="16" /></button>
                <button v-if="views[item.panel.id]?.agent?.installed" type="button" :disabled="panelBusy(item.panel)" :title="views[item.panel.id]?.agent?.telemetry_enabled === false ? t('monitor.start') : t('monitor.stop')" :aria-label="views[item.panel.id]?.agent?.telemetry_enabled === false ? t('monitor.start') : t('monitor.stop')" @click="toggleTelemetry(item.panel)">
                  <UiIcon :icon="views[item.panel.id]?.agent?.telemetry_enabled === false ? Play : Pause" :size="16" />
                </button>
                <button v-if="views[item.panel.id]?.agent?.status === 'missing' && item.panel.host_id !== 'local'" type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.install')" :aria-label="t('monitor.install')" @click="installAgent(item.panel)"><UiIcon :icon="Download" :size="16" /></button>
                <button v-if="installStatus[item.panel.id] === 'error'" type="button" :title="t('monitor.manualInstall')" :aria-label="t('monitor.manualInstall')" @click="openInstall(item.panel)"><UiIcon :icon="Wrench" :size="16" /></button>
                <button v-if="views[item.panel.id]?.agent?.need_upgrade" type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.upgrade')" @click="upgrade(item.panel)">↑</button>
                <button v-if="views[item.panel.id]?.agent?.installed" type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.uninstall')" @click="uninstall(item.panel)"><UiIcon :icon="Trash2" :size="16" /></button>
                <button type="button" :disabled="panelBusy(item.panel)" :title="t('monitor.remove')" @click="closePanel(item.panel)"><UiIcon :icon="X" :size="16" /></button>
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
        :busy="panelBusy(selectedPanel) || (loading && !views[selectedId])"
        :busy-text="busyText(selectedPanel) || t('monitor.refreshing')"
        :host-name="hostName(selectedPanel.host_id)"
        @close="selectedId = ''"
        @back="selectedId = ''"
        @install="installAgent(selectedPanel)"
        @manual-install="openInstall(selectedPanel)"
        @toggle-telemetry="toggleTelemetry(selectedPanel)"
        @reset-telemetry="resetTelemetry(selectedPanel)"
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
      @saved="refreshViewsWithBusy"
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
  position: relative;
}
.workspace-sidebar {
  position: absolute;
  left: 0;
  top: 0;
  bottom: 0;
  width: 188px;
  padding: 12px 8px;
  border-right: 1px solid var(--border);
  background: var(--bg-base, #f3f3f5);
  z-index: 4;
}
.workspace-title { padding: 4px 8px 10px; color: var(--text-muted); font-size: 12px; }
.workspace-item, .workspace-add { width: 100%; border: 0; background: transparent; color: var(--text); border-radius: 8px; padding: 9px 10px; display: flex; align-items: center; justify-content: space-between; gap: 8px; cursor: pointer; text-align: left; }
.workspace-item:disabled, .workspace-add:disabled { opacity: 0.55; cursor: default; }
.workspace-item { font-weight: 400; }
.workspace-item.active { background: var(--bg-hover); font-weight: 400; }
.workspace-item small { color: var(--text-muted); }
.workspace-add { margin-top: 8px; justify-content: flex-start; color: var(--text-muted); }
.workspace-menu { position: fixed; z-index: 20; min-width: 140px; padding: 4px; border: 1px solid var(--border); border-radius: 8px; background: var(--bg-elevated); box-shadow: var(--shadow); }
.workspace-menu button { display: block; width: 100%; padding: 7px 10px; border: 0; border-radius: 5px; background: transparent; color: var(--text); text-align: left; cursor: pointer; }
.workspace-menu button:hover { background: var(--bg-hover); }
.workspace-menu button.danger { color: var(--danger, #c53030); }
.workspace-menu button.danger:hover { background: color-mix(in srgb, var(--danger, #c53030) 12%, transparent); }
.toolbar, .overview, .list, .detail-view, .empty { margin-left: 188px; }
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
.toolbar :deep(.ui-select) {
  width: 80px;
}
.toolbar :deep(.ui-select-trigger) {
  height: 32px;
  border-radius: 8px;
}
.toolbar > button,
.toolbar :deep(.ui-button) {
  min-height: 32px;
  border-radius: 8px;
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
  border-radius: 8px;
  box-sizing: border-box;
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
  position: relative;
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow: auto;
}
.list-loading {
  position: absolute;
  inset: 0;
  z-index: 4;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-muted);
  font-size: 12px;
  background: color-mix(in srgb, var(--bg-elevated) 72%, transparent);
}
.spinner {
  width: 14px;
  height: 14px;
  flex-shrink: 0;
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
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--text-muted);
}
.agent-status.running {
  color: var(--success, #268a45);
}
.agent-status.busy {
  color: var(--text-muted);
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
.row-actions button:disabled {
  opacity: 0.45;
  cursor: default;
}
.detail-view {
  /* 侧栏是绝对定位，详情宽度必须扣掉左边 188px，否则会整块向右溢出窗口 */
  width: auto;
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
  gap: 8px;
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
