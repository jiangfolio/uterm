<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import {
  Box,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Copy,
  Container,
  HardDrive,
  Layers,
  Network,
  Play,
  RefreshCw,
  RotateCw,
  ScrollText,
  Search,
  Square,
  Trash2,
} from "@lucide/vue";
import { useI18n } from "vue-i18n";
import ContextMenu from "@/components/ContextMenu.vue";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import { dockerApi } from "@/services/api";
import { writeClipboard } from "@/services/clipboard";
import { confirmDialog, promptDialog } from "@/services/dialog";
import { getPref, setPref } from "@/services/prefs";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";
import { highlightInspect, highlightLogs } from "./dockerLogs";
import "highlight.js/styles/github.css";

const { t } = useI18n();
const hosts = useHostsStore();
const win = useWindowStore();
const tab = ref("containers");
const keyword = ref("");
const loading = ref(false);
const paneLoading = ref(false);
const error = ref("");
const hostId = ref(readHost());
const showStopped = ref(true);
const containers = ref<any[]>([]);
const images = ref<any[]>([]);
const volumes = ref<any[]>([]);
const networks = ref<any[]>([]);
const selected = ref<any>(null);
const detailTab = ref("logs");
const logs = ref("");
const inspect = ref("");
const expanded = ref<Record<string, boolean>>({});
const paneEl = ref<HTMLElement | null>(null);
const dockerEl = ref<HTMLElement | null>(null);
const copyMenu = ref<any>(null);
let timer: number | null = null;
let refreshing = false;
let pendingForce = false;

const navItems = [
  { id: "containers", icon: Container },
  { id: "compose", icon: Layers },
  { id: "images", icon: Box },
  { id: "volumes", icon: HardDrive },
  { id: "networks", icon: Network },
];
const defaultNetworks = new Set(["bridge", "host", "none"]);
const targetHost = computed(() => hostId.value || "local");
const hostOptions = computed(() => [
  { id: "local", name: t("docker.local") },
  ...hosts.hosts.map((item) => ({ id: item.id, name: item.name || item.address || item.id })),
]);
const query = computed(() => keyword.value.trim().toLowerCase());

const shownContainers = computed(() => {
  // 1. 先按是否展示已停止容器过滤
  // 2. 再按名称、镜像、端口做搜索
  return containers.value.filter((row) => {
    if (!showStopped.value && row.state !== "running") {
      return false;
    }
    return matchRow(row, [row.name, row.image, row.status, row.ports, row.project, row.id]);
  });
});
const shownImages = computed(() => images.value.filter((row) => matchRow(row, [row.name, row.id])));
const shownVolumes = computed(() => volumes.value.filter((row) => matchRow(row, [row.name, row.driver, row.used_by])));
const shownNetworks = computed(() => networks.value.filter((row) => matchRow(row, [row.name, row.subnet, row.driver, row.scope])));
const highlightedLogs = computed(() => highlightLogs(logs.value || t("docker.emptyLogs")));
const highlightedInspect = computed(() => highlightInspect(inspect.value || "{}"));
const composeTree = computed(() => {
  // 1. 只收带 compose 项目标签的容器
  // 2. 按是否展示已停止容器、搜索词过滤
  // 3. 项目名命中时保留全部子容器，否则只留命中的子容器
  const groups = new Map<string, any>();
  for (const row of containers.value) {
    const project = String(row.project || "").trim();
    if (!project) {
      continue;
    }
    if (!showStopped.value && row.state !== "running") {
      continue;
    }
    let group = groups.get(project);
    if (!group) {
      group = { name: project, running: 0, total: 0, containers: [] as any[], hit: false };
      groups.set(project, group);
    }
    group.total += 1;
    if (row.state === "running") {
      group.running += 1;
    }
    const childHit = matchRow(row, [row.name, row.image, row.status, row.ports, row.id, project]);
    const projectHit = !query.value || project.toLowerCase().includes(query.value);
    if (childHit || projectHit) {
      group.hit = true;
      group.containers.push(row);
    }
  }
  return [...groups.values()]
    .filter((group) => group.hit)
    .sort((a, b) => String(a.name).localeCompare(String(b.name)));
});

/** 读取上次选择的 Docker 主机，缺省本机。 */
function readHost() {
  const raw = String(getPref("uterm.docker.host") || "local").trim();
  return raw || "local";
}

/** 行数据是否命中当前搜索词。 */
function matchRow(row: any, fields: any[]) {
  if (!query.value) {
    return true;
  }
  return fields.some((item) => String(item || "").toLowerCase().includes(query.value));
}

/** 把字节数格式成镜像大小。 */
function formatSize(value: any) {
  const size = Number(value) || 0;
  if (size < 1024) {
    return `${size} B`;
  }
  if (size < 1024 * 1024) {
    return `${(size / 1024).toFixed(1)} KB`;
  }
  if (size < 1024 * 1024 * 1024) {
    return `${(size / (1024 * 1024)).toFixed(1)} MB`;
  }
  return `${(size / (1024 * 1024 * 1024)).toFixed(1)} GB`;
}

/** 把 Unix 秒格式成本地时间。 */
function formatCreated(value: any) {
  const sec = Number(value) || 0;
  if (sec <= 0) {
    return "—";
  }
  return new Date(sec * 1000).toLocaleString();
}

/** 截短镜像或容器 ID，列表里只展示前 12 位。 */
function shortId(value: any) {
  const text = String(value || "").replace(/^sha256:/, "");
  return text.slice(0, 12) || "—";
}

/** 容器状态点颜色：运行中绿色，其余灰色。 */
function stateClass(row: any) {
  return row?.state === "running" ? "running" : "stopped";
}

/** 默认网络不允许删除，对齐官方 Desktop 的保护。 */
function canRemoveNetwork(row: any) {
  return !defaultNetworks.has(String(row?.name || ""));
}

/** Compose 项目默认展开，便于直接看到下属容器。 */
function isExpanded(name: string) {
  return expanded.value[name] !== false;
}

/** 切换 Compose 项目的展开状态。 */
function toggleProject(name: string) {
  expanded.value = { ...expanded.value, [name]: !isExpanded(name) };
}

/** 划选项目名时不折叠，避免复制时误收起。 */
function toggleProjectIfIdle(name: string) {
  if (dockerSelection()) {
    return;
  }
  toggleProject(name);
}

/** Compose 项目状态：全停、全开或部分运行。 */
function composeStatus(group: any) {
  if (!group || group.running <= 0) {
    return t("docker.stopped");
  }
  if (group.running === group.total) {
    return t("docker.running");
  }
  return t("docker.partial");
}

/** 项目状态点：有容器在跑就显示运行中。 */
function composeStateClass(group: any) {
  return group?.running > 0 ? "running" : "stopped";
}

/** 按当前资源类型拉取列表。 */
async function load(force = false) {
  // 1. 轮询进行中时，切换主机或标签先记下，等当前请求结束再拉
  // 2. 划选文字时跳过静默轮询，避免重绘清掉选区
  // 3. 切换和手动刷新显示加载反馈；后台轮询不打断当前画面
  // 4. 按当前标签请求对应 Docker 资源，详情页再同步状态与日志
  if (refreshing) {
    if (force) {
      pendingForce = true;
      loading.value = true;
    }
    return;
  }
  if (!force && dockerSelection()) {
    return;
  }
  refreshing = true;
  if (force) {
    loading.value = true;
  }
  error.value = "";
  try {
    if (tab.value === "containers" || tab.value === "compose" || selected.value?.kind === "container") {
      containers.value = ((await dockerApi.ListContainers(targetHost.value)) || []) as any[];
    }
    if (tab.value === "images") {
      images.value = ((await dockerApi.ListImages(targetHost.value)) || []) as any[];
    } else if (tab.value === "volumes") {
      volumes.value = ((await dockerApi.ListVolumes(targetHost.value)) || []) as any[];
    } else if (tab.value === "networks") {
      networks.value = ((await dockerApi.ListNetworks(targetHost.value)) || []) as any[];
    }
    await syncDetail();
  } catch (err: any) {
    error.value = err?.message || t("docker.loadFailed");
  } finally {
    refreshing = false;
    if (pendingForce) {
      pendingForce = false;
      void load(true);
      return;
    }
    loading.value = false;
  }
}

/** 详情页跟随最新容器状态；容器已删除则回到列表。 */
async function syncDetail() {
  if (selected.value?.kind !== "container") {
    return;
  }
  const next = containers.value.find((item) => item.id === selected.value.id);
  if (!next) {
    closeDetail();
    return;
  }
  selected.value = { ...next, kind: "container" };
  if (detailTab.value === "logs" && !dockerSelection()) {
    await loadLogs(false);
  }
}

/** 执行写操作后立刻刷新当前列表。 */
async function run(task: () => Promise<any>) {
  try {
    await task();
    await load(true);
  } catch (err: any) {
    win.showToast(err?.message || t("docker.opFailed"));
  }
}

/** 危险操作先确认再执行。 */
async function confirmRun(message: string, task: () => Promise<any>) {
  const ok = await confirmDialog(t("docker.confirm"), message, true);
  if (ok) {
    await run(task);
  }
}

/** 划选文字时不进入详情，避免复制名称时误点开。 */
function openContainerIfIdle(row: any) {
  if (dockerSelection()) {
    return;
  }
  void openContainer(row);
}

/** 打开容器详情，默认看日志。 */
async function openContainer(row: any) {
  selected.value = { ...row, kind: "container" };
  detailTab.value = "logs";
  logs.value = "";
  inspect.value = "";
  paneLoading.value = true;
  try {
    await loadLogs(true);
  } finally {
    paneLoading.value = false;
  }
}

/** 关闭详情回到资源列表。 */
function closeDetail() {
  selected.value = null;
  logs.value = "";
  inspect.value = "";
}

/** 当前详情页可复制的原文：日志或 Inspect。 */
function paneText() {
  if (detailTab.value === "inspect") {
    return String(inspect.value || "");
  }
  return String(logs.value || "");
}

/** 读取 Docker 页内的划选文本。 */
function dockerSelection() {
  // 1. 没有选区时返回空
  // 2. 选区必须落在 Docker 工作台内，避免误拷其它页面文字
  const sel = window.getSelection();
  if (!sel || sel.isCollapsed || sel.rangeCount === 0 || !dockerEl.value) {
    return "";
  }
  if (!dockerEl.value.contains(sel.anchorNode) || !dockerEl.value.contains(sel.focusNode)) {
    return "";
  }
  return String(sel.toString() || "");
}

/** 读取日志/Inspect 区域内的划选文本。 */
function selectedPaneText() {
  const text = dockerSelection();
  if (!text || !paneEl.value) {
    return "";
  }
  const sel = window.getSelection();
  if (!sel || !paneEl.value.contains(sel.anchorNode) || !paneEl.value.contains(sel.focusNode)) {
    return "";
  }
  return text;
}

/** 复制单元格里的完整值，并拦住行点击。 */
async function copyValue(event: any, value: any) {
  event?.stopPropagation?.();
  await copyText(String(value || ""), true);
}

/** 把文本写入系统剪贴板。 */
async function copyText(text: string, notify = true) {
  const value = String(text || "");
  if (!value) {
    return;
  }
  try {
    await writeClipboard(value);
    if (notify) {
      win.showToast(t("docker.copied"));
    }
  } catch (err: any) {
    win.showToast(err?.message || t("docker.copyFailed"));
  }
}

/** 复制当前详情内容；有划选时只复制选中部分。 */
async function copyPane(notify = true) {
  await copyText(selectedPaneText() || paneText(), notify);
}

/** 右键目标：优先划选，否则取单元格完整值。 */
function copyValueFromEvent(event: any) {
  const selected = dockerSelection();
  if (selected) {
    return selected;
  }
  const node = (event?.target as HTMLElement | null)?.closest?.("[data-copy]") as HTMLElement | null;
  return String(node?.dataset?.copy || "").trim();
}

/** 拦截系统复制，改走 Wails 剪贴板。 */
function onDockerCopy(event: ClipboardEvent) {
  const text = dockerSelection();
  if (!text) {
    return;
  }
  event.preventDefault();
  event.clipboardData?.setData("text/plain", text);
  void copyText(text, false);
}

/** Docker 页 Ctrl/Cmd+C：有划选复制选区；详情页无划选则复制日志或 Inspect 全文。 */
function onDockerCopyKey(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || event.key.toLowerCase() !== "c") {
    return;
  }
  const target = event.target as HTMLElement | null;
  if (target?.closest?.("textarea, input, [contenteditable='true']")) {
    return;
  }
  const picked = dockerSelection();
  if (picked) {
    event.preventDefault();
    void copyText(picked, false);
    return;
  }
  if (!selected.value || !paneText()) {
    return;
  }
  event.preventDefault();
  void copyPane(true);
}

/** 划选或可复制单元格上右键弹出复制菜单。 */
function onCopyMenu(event: MouseEvent) {
  const text = copyValueFromEvent(event);
  if (!text) {
    return;
  }
  event.preventDefault();
  copyMenu.value = { x: event.clientX, y: event.clientY, text };
}

/** 执行复制菜单。 */
async function onCopyMenuSelect(action: string) {
  const text = String(copyMenu.value?.text || "");
  copyMenu.value = null;
  if (action !== "copy" || !text) {
    return;
  }
  await copyText(text, true);
}

/** 读取容器最近日志。 */
async function loadLogs(notify: boolean) {
  if (!selected.value?.id) {
    return;
  }
  try {
    logs.value = String((await dockerApi.ContainerLogs(targetHost.value, selected.value.id)) || t("docker.emptyLogs"));
  } catch (err: any) {
    if (notify) {
      win.showToast(err?.message || t("docker.opFailed"));
    }
  }
}

/** 读取容器 Inspect JSON。 */
async function loadInspect() {
  if (!selected.value?.id) {
    return;
  }
  try {
    inspect.value = String((await dockerApi.ContainerInspect(targetHost.value, selected.value.id)) || "{}");
  } catch (err: any) {
    win.showToast(err?.message || t("docker.opFailed"));
  }
}

/** 切换日志或 Inspect 时给出加载反馈。 */
async function loadPane(notify: boolean) {
  paneLoading.value = true;
  try {
    if (detailTab.value === "logs") {
      await loadLogs(notify);
      return;
    }
    await loadInspect();
  } finally {
    paneLoading.value = false;
  }
}

/** 拉取镜像；输入为空则取消。 */
async function pullImage() {
  const name = await promptDialog(t("docker.pull"), "nginx:latest");
  if (!name) {
    return;
  }
  await run(() => dockerApi.PullImage(targetHost.value, name));
}

/** 切换主机后记住选择并重新加载。 */
async function changeHost() {
  // 1. 先清掉上一台主机的列表，避免旧数据被当成新主机结果
  // 2. 记住选择并强制刷新，期间显示加载反馈
  closeDetail();
  containers.value = [];
  images.value = [];
  volumes.value = [];
  networks.value = [];
  error.value = "";
  loading.value = true;
  await setPref("uterm.docker.host", targetHost.value);
  await load(true);
}

/** 切换资源类型时退出详情并刷新。 */
function changeTab(name: string) {
  if (tab.value === name && !selected.value) {
    return;
  }
  tab.value = name;
  keyword.value = "";
  closeDetail();
  loading.value = true;
  void load(true);
}

watch(detailTab, () => {
  if (selected.value?.kind !== "container") {
    return;
  }
  void loadPane(true);
});

onMounted(async () => {
  await hosts.load("");
  if (hostId.value !== "local" && !hosts.hosts.some((item) => item.id === hostId.value)) {
    hostId.value = "local";
  }
  await load(true);
  timer = window.setInterval(() => {
    void load();
  }, 8000);
  window.addEventListener("keydown", onDockerCopyKey, true);
});
onUnmounted(() => {
  if (timer) {
    window.clearInterval(timer);
  }
  window.removeEventListener("keydown", onDockerCopyKey, true);
});
</script>

<template>
  <!-- Docker 工作台：左侧资源导航 + 右侧列表/详情，操作贴近官方 Desktop -->
  <section ref="dockerEl" class="docker" @copy="onDockerCopy" @contextmenu="onCopyMenu">
    <aside class="nav">
      <label class="host">
        <span>{{ t("docker.host") }}</span>
        <select v-model="hostId" :disabled="loading" @change="changeHost">
          <option v-for="item in hostOptions" :key="item.id" :value="item.id">{{ item.name }}</option>
        </select>
      </label>
      <button
        v-for="item in navItems"
        :key="item.id"
        class="nav-btn"
        :class="{ active: tab === item.id && !selected }"
        type="button"
        @click="changeTab(item.id)"
      >
        <UiIcon :icon="item.icon" :size="16" />
        <span>{{ t(`docker.tab.${item.id}`) }}</span>
      </button>
    </aside>
    <div class="main">
      <template v-if="!selected">
        <header class="toolbar">
          <div class="search">
            <UiIcon :icon="Search" :size="15" />
            <UiInput v-model="keyword" :placeholder="t('docker.search')" />
          </div>
          <div class="toolbar-right">
            <label v-if="tab === 'containers' || tab === 'compose'" class="toggle">
              <input v-model="showStopped" type="checkbox" />
              <i />
              <span>{{ t("docker.showStopped") }}</span>
            </label>
            <UiButton v-if="tab === 'images'" variant="primary" @click="pullImage">{{ t("docker.pull") }}</UiButton>
            <UiButton icon :title="t('docker.refresh')" :disabled="loading" @click="load(true)">
              <UiIcon :icon="RefreshCw" :size="15" :class="{ spin: loading }" />
            </UiButton>
          </div>
        </header>
        <p v-if="error" class="error">{{ error }}</p>
        <div class="table-wrap">
          <div v-if="loading" class="list-loading">
            <span class="spinner" />
            <span>{{ t("docker.loading") }}</span>
          </div>
          <!-- 容器列表：列与官方 Desktop 一致，行内启停删除 -->
          <table v-if="tab === 'containers'">
            <thead>
              <tr>
                <th>{{ t("docker.name") }}</th>
                <th>{{ t("docker.image") }}</th>
                <th>{{ t("docker.status") }}</th>
                <th>{{ t("docker.ports") }}</th>
                <th class="actions">{{ t("docker.actions") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="shownContainers.length === 0">
                <td class="empty" colspan="5">{{ t("docker.empty") }}</td>
              </tr>
              <tr v-for="row in shownContainers" :key="row.id" class="clickable" @click="openContainerIfIdle(row)">
                <td class="copyable" :data-copy="row.name">
                  <span class="name-cell">
                    <span class="dot" :class="stateClass(row)" />
                    <strong>{{ row.name }}</strong>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.name)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td class="copyable" :data-copy="row.image" :title="row.image">
                  <span class="copy-line">
                    <span class="clip">{{ row.image }}</span>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.image)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td class="copyable" :data-copy="row.status">{{ row.status }}</td>
                <td class="copyable" :data-copy="row.ports" :title="row.ports">{{ row.ports || "—" }}</td>
                <td class="actions" @click.stop>
                  <button
                    class="icon-btn"
                    type="button"
                    :title="row.state === 'running' ? t('docker.stop') : t('docker.start')"
                    @click="row.state === 'running'
                      ? confirmRun(t('docker.stopConfirm', { name: row.name }), () => dockerApi.StopContainer(targetHost, row.id))
                      : run(() => dockerApi.StartContainer(targetHost, row.id))"
                  >
                    <UiIcon :icon="row.state === 'running' ? Square : Play" :size="14" />
                  </button>
                  <button class="icon-btn" type="button" :title="t('docker.restart')" @click="run(() => dockerApi.RestartContainer(targetHost, row.id))">
                    <UiIcon :icon="RotateCw" :size="14" />
                  </button>
                  <button
                    class="icon-btn danger"
                    type="button"
                    :title="t('docker.remove')"
                    @click="confirmRun(t('docker.removeConfirm', { name: row.name }), () => dockerApi.RemoveContainer(targetHost, row.id))"
                  >
                    <UiIcon :icon="Trash2" :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <!-- Compose 树：项目为父节点，容器沿连接线挂在下面 -->
          <table v-else-if="tab === 'compose'" class="compose-tree">
            <thead>
              <tr>
                <th>{{ t("docker.name") }}</th>
                <th>{{ t("docker.image") }}</th>
                <th>{{ t("docker.status") }}</th>
                <th>{{ t("docker.ports") }}</th>
                <th class="actions">{{ t("docker.actions") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="composeTree.length === 0">
                <td class="empty" colspan="5">{{ t("docker.empty") }}</td>
              </tr>
              <template v-for="group in composeTree" :key="group.name">
                <tr class="project clickable" @click="toggleProjectIfIdle(group.name)">
                  <td class="tree-cell copyable" :data-copy="group.name">
                    <span class="name-cell">
                      <button class="icon-btn twisty" type="button" :title="isExpanded(group.name) ? t('docker.collapse') : t('docker.expand')" @click.stop="toggleProject(group.name)">
                        <UiIcon :icon="isExpanded(group.name) ? ChevronDown : ChevronRight" :size="14" />
                      </button>
                      <UiIcon :icon="Layers" :size="14" />
                      <span class="dot" :class="composeStateClass(group)" />
                      <strong>{{ group.name }}</strong>
                      <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, group.name)">
                        <UiIcon :icon="Copy" :size="12" />
                      </button>
                      <small>{{ group.running }}/{{ group.total }}</small>
                    </span>
                  </td>
                  <td>—</td>
                  <td>{{ composeStatus(group) }}</td>
                  <td>—</td>
                  <td class="actions" @click.stop>
                    <button class="icon-btn" type="button" :title="t('docker.start')" @click="run(() => dockerApi.StartCompose(targetHost, group.name))">
                      <UiIcon :icon="Play" :size="14" />
                    </button>
                    <button
                      class="icon-btn"
                      type="button"
                      :title="t('docker.stop')"
                      @click="confirmRun(t('docker.stopConfirm', { name: group.name }), () => dockerApi.StopCompose(targetHost, group.name))"
                    >
                      <UiIcon :icon="Square" :size="14" />
                    </button>
                    <button class="icon-btn" type="button" :title="t('docker.restart')" @click="run(() => dockerApi.RestartCompose(targetHost, group.name))">
                      <UiIcon :icon="RotateCw" :size="14" />
                    </button>
                  </td>
                </tr>
                <tr
                  v-for="(row, index) in group.containers"
                  v-show="isExpanded(group.name)"
                  :key="row.id"
                  class="child clickable"
                  :class="{ last: index === group.containers.length - 1 }"
                  @click="openContainerIfIdle(row)"
                >
                  <td class="tree-cell copyable" :data-copy="row.name">
                    <span class="tree-name">
                      <span class="tree-branch" aria-hidden="true" />
                      <span class="name-cell child-name">
                        <span class="dot" :class="stateClass(row)" />
                        <strong>{{ row.name }}</strong>
                        <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.name)">
                          <UiIcon :icon="Copy" :size="12" />
                        </button>
                      </span>
                    </span>
                  </td>
                  <td class="copyable" :data-copy="row.image" :title="row.image">
                    <span class="copy-line">
                      <span class="clip">{{ row.image }}</span>
                      <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.image)">
                        <UiIcon :icon="Copy" :size="12" />
                      </button>
                    </span>
                  </td>
                  <td class="copyable" :data-copy="row.status">{{ row.status }}</td>
                  <td class="copyable" :data-copy="row.ports" :title="row.ports">{{ row.ports || "—" }}</td>
                  <td class="actions" @click.stop>
                    <button
                      class="icon-btn"
                      type="button"
                      :title="row.state === 'running' ? t('docker.stop') : t('docker.start')"
                      @click="row.state === 'running'
                        ? confirmRun(t('docker.stopConfirm', { name: row.name }), () => dockerApi.StopContainer(targetHost, row.id))
                        : run(() => dockerApi.StartContainer(targetHost, row.id))"
                    >
                      <UiIcon :icon="row.state === 'running' ? Square : Play" :size="14" />
                    </button>
                    <button class="icon-btn" type="button" :title="t('docker.restart')" @click="run(() => dockerApi.RestartContainer(targetHost, row.id))">
                      <UiIcon :icon="RotateCw" :size="14" />
                    </button>
                    <button
                      class="icon-btn danger"
                      type="button"
                      :title="t('docker.remove')"
                      @click="confirmRun(t('docker.removeConfirm', { name: row.name }), () => dockerApi.RemoveContainer(targetHost, row.id))"
                    >
                      <UiIcon :icon="Trash2" :size="14" />
                    </button>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
          <!-- 镜像列表：拉取后可删除 -->
          <table v-else-if="tab === 'images'">
            <thead>
              <tr>
                <th>{{ t("docker.name") }}</th>
                <th>{{ t("docker.id") }}</th>
                <th>{{ t("docker.created") }}</th>
                <th>{{ t("docker.size") }}</th>
                <th>{{ t("docker.usedBy") }}</th>
                <th class="actions">{{ t("docker.actions") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="shownImages.length === 0">
                <td class="empty" colspan="6">{{ t("docker.empty") }}</td>
              </tr>
              <tr v-for="row in shownImages" :key="row.id">
                <td class="copyable" :data-copy="row.name" :title="row.name">
                  <span class="copy-line">
                    <strong class="clip">{{ row.name }}</strong>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.name)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td class="copyable" :data-copy="row.id" :title="row.id">
                  <span class="copy-line">
                    <span class="clip">{{ shortId(row.id) }}</span>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.id)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td>{{ formatCreated(row.created) }}</td>
                <td>{{ formatSize(row.size) }}</td>
                <td>{{ row.used_by }}</td>
                <td class="actions">
                  <button
                    class="icon-btn danger"
                    type="button"
                    :title="t('docker.remove')"
                    @click="confirmRun(t('docker.removeConfirm', { name: row.name }), () => dockerApi.RemoveImage(targetHost, row.id))"
                  >
                    <UiIcon :icon="Trash2" :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <!-- 卷列表 -->
          <table v-else-if="tab === 'volumes'">
            <thead>
              <tr>
                <th>{{ t("docker.name") }}</th>
                <th>{{ t("docker.driver") }}</th>
                <th>{{ t("docker.scope") }}</th>
                <th>{{ t("docker.usedBy") }}</th>
                <th class="actions">{{ t("docker.actions") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="shownVolumes.length === 0">
                <td class="empty" colspan="5">{{ t("docker.empty") }}</td>
              </tr>
              <tr v-for="row in shownVolumes" :key="row.name">
                <td class="copyable" :data-copy="row.name" :title="row.name">
                  <span class="copy-line">
                    <strong class="clip">{{ row.name }}</strong>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.name)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td>{{ row.driver }}</td>
                <td>{{ row.scope }}</td>
                <td class="copyable" :data-copy="row.used_by" :title="row.used_by">{{ row.used_by || "—" }}</td>
                <td class="actions">
                  <button
                    class="icon-btn danger"
                    type="button"
                    :title="t('docker.remove')"
                    @click="confirmRun(t('docker.removeConfirm', { name: row.name }), () => dockerApi.RemoveVolume(targetHost, row.name))"
                  >
                    <UiIcon :icon="Trash2" :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
          <!-- 网络列表：默认网络不提供删除 -->
          <table v-else>
            <thead>
              <tr>
                <th>{{ t("docker.name") }}</th>
                <th>{{ t("docker.subnet") }}</th>
                <th>{{ t("docker.driver") }}</th>
                <th>{{ t("docker.scope") }}</th>
                <th class="actions">{{ t("docker.actions") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="shownNetworks.length === 0">
                <td class="empty" colspan="5">{{ t("docker.empty") }}</td>
              </tr>
              <tr v-for="row in shownNetworks" :key="row.id">
                <td class="copyable" :data-copy="row.name">
                  <span class="copy-line">
                    <strong class="clip">{{ row.name }}</strong>
                    <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, row.name)">
                      <UiIcon :icon="Copy" :size="12" />
                    </button>
                  </span>
                </td>
                <td class="copyable" :data-copy="row.subnet">{{ row.subnet || "—" }}</td>
                <td>{{ row.driver }}</td>
                <td>{{ row.scope }}</td>
                <td class="actions">
                  <button
                    v-if="canRemoveNetwork(row)"
                    class="icon-btn danger"
                    type="button"
                    :title="t('docker.remove')"
                    @click="confirmRun(t('docker.removeConfirm', { name: row.name }), () => dockerApi.RemoveNetwork(targetHost, row.id))"
                  >
                    <UiIcon :icon="Trash2" :size="14" />
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <!-- 容器详情：返回、启停、日志和 Inspect，对齐 Desktop 容器页 -->
      <template v-else>
        <header class="detail-head">
          <button class="back" type="button" :title="t('docker.back')" @click="closeDetail">
            <UiIcon :icon="ChevronLeft" :size="16" />
          </button>
          <span class="dot" :class="stateClass(selected)" />
          <div class="detail-title">
            <span class="copy-line">
              <strong class="copyable" :data-copy="selected.name">{{ selected.name }}</strong>
              <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, selected.name)">
                <UiIcon :icon="Copy" :size="12" />
              </button>
            </span>
            <span class="copy-line">
              <small class="copyable" :data-copy="selected.image" :title="selected.id">{{ selected.image }} · {{ selected.status }}</small>
              <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, selected.image)">
                <UiIcon :icon="Copy" :size="12" />
              </button>
              <button class="icon-btn copy-mini" type="button" :title="t('docker.copy')" @click="copyValue($event, selected.id)">
                <UiIcon :icon="Copy" :size="12" />
              </button>
            </span>
          </div>
          <div class="detail-ops">
            <UiButton
              v-if="selected.state === 'running'"
              @click="confirmRun(t('docker.stopConfirm', { name: selected.name }), () => dockerApi.StopContainer(targetHost, selected.id))"
            >
              {{ t("docker.stop") }}
            </UiButton>
            <UiButton v-else variant="primary" @click="run(() => dockerApi.StartContainer(targetHost, selected.id))">{{ t("docker.start") }}</UiButton>
            <UiButton @click="run(() => dockerApi.RestartContainer(targetHost, selected.id))">{{ t("docker.restart") }}</UiButton>
            <UiButton
              variant="danger"
              @click="confirmRun(t('docker.removeConfirm', { name: selected.name }), () => dockerApi.RemoveContainer(targetHost, selected.id))"
            >
              {{ t("docker.remove") }}
            </UiButton>
          </div>
        </header>
        <div class="detail-tabs">
          <button type="button" :class="{ active: detailTab === 'logs' }" @click="detailTab = 'logs'">
            <UiIcon :icon="ScrollText" :size="14" />
            {{ t("docker.logs") }}
          </button>
          <button type="button" :class="{ active: detailTab === 'inspect' }" @click="detailTab = 'inspect'">
            {{ t("docker.inspect") }}
          </button>
          <UiButton class="copy-btn" icon :title="t('docker.copy')" @click="copyPane(true)">
            <UiIcon :icon="Copy" :size="14" />
          </UiButton>
        </div>
        <div class="pane-wrap">
          <div v-if="paneLoading" class="list-loading">
            <span class="spinner" />
            <span>{{ t("docker.loading") }}</span>
          </div>
          <pre
            v-if="detailTab === 'logs'"
            ref="paneEl"
            class="pane hljs"
            tabindex="0"
            :data-copy="paneText()"
            v-html="highlightedLogs"
          />
          <pre
            v-else
            ref="paneEl"
            class="pane hljs"
            tabindex="0"
            :data-copy="paneText()"
            v-html="highlightedInspect"
          />
        </div>
      </template>
    </div>
    <ContextMenu
      v-if="copyMenu"
      :x="copyMenu.x"
      :y="copyMenu.y"
      :items="[{ id: 'copy', label: t('docker.copy') }]"
      @select="onCopyMenuSelect"
      @close="copyMenu = null"
    />
  </section>
</template>

<style scoped lang="scss">
.docker {
  width: 100%;
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: grid;
  grid-template-columns: 200px minmax(0, 1fr);
  background: var(--bg-elevated);
  overflow: hidden;
}
.nav {
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 12px 10px;
  border-right: 1px solid var(--border);
  background: var(--bg);
}
.host {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 12px;
  color: var(--text-muted);
}
.host select {
  width: 100%;
  height: 32px;
  border: 1px solid var(--border);
  border-radius: 8px;
  background: var(--bg-elevated);
  color: var(--text);
  padding: 0 8px;
}
.nav-btn {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 34px;
  border: 0;
  border-radius: 8px;
  padding: 0 10px;
  background: transparent;
  color: var(--text-muted);
  text-align: left;
}
.nav-btn:hover {
  background: var(--bg-hover);
  color: var(--text);
}
.nav-btn.active {
  background: var(--bg-active);
  color: var(--text);
}
.main {
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  user-select: text;
  -webkit-user-select: text;
}
.main button,
.main .icon-btn,
.main .toggle,
.main .actions,
.nav {
  user-select: none;
  -webkit-user-select: none;
}
.copyable {
  cursor: text;
}
.toolbar,
.detail-head {
  flex-shrink: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 12px;
  border-bottom: 1px solid var(--border);
}
.toolbar-right {
  margin-left: auto;
  display: flex;
  align-items: center;
  gap: 8px;
}
.search {
  flex: 1;
  min-width: 180px;
  max-width: 360px;
  position: relative;
}
.search :deep(svg) {
  position: absolute;
  left: 10px;
  top: 8px;
  color: var(--text-muted);
  pointer-events: none;
}
.search :deep(.ui-input) {
  padding-left: 30px;
}
.toggle {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 32px;
  font-size: 12px;
  color: var(--text-muted);
  white-space: nowrap;
  cursor: pointer;
}
.toggle input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}
.toggle i {
  width: 16px;
  height: 16px;
  display: grid;
  place-items: center;
  flex: none;
  border: 1.5px solid color-mix(in srgb, var(--text-muted) 45%, var(--border));
  border-radius: 5px;
  background: var(--bg-elevated);
}
.toggle input:checked + i {
  border-color: var(--accent);
  background: var(--accent);
}
.toggle input:checked + i::after {
  content: "";
  width: 4px;
  height: 8px;
  margin-top: -1px;
  border: solid var(--accent-text);
  border-width: 0 1.5px 1.5px 0;
  transform: rotate(45deg);
}
.toggle input:focus-visible + i {
  box-shadow: var(--focus);
}
.table-wrap,
.pane-wrap {
  position: relative;
  flex: 1;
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
  border: 2px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.7s linear infinite;
}
:deep(.spin) {
  animation: spin 0.7s linear infinite;
}
@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
table {
  width: 100%;
  border-collapse: separate;
  border-spacing: 0;
  font-size: 13px;
}
th,
td {
  height: 40px;
  padding: 0 12px;
  text-align: left;
  border-bottom: 1px solid var(--border);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  max-width: 280px;
  vertical-align: middle;
  box-sizing: border-box;
}
th {
  position: sticky;
  top: 0;
  z-index: 3;
  background: var(--bg-elevated);
  color: var(--text-muted);
  font-weight: 500;
  font-size: 12px;
}
tbody {
  position: relative;
  z-index: 0;
}
tbody tr {
  height: 40px;
  cursor: default;
}
tbody tr:hover {
  background: var(--bg-hover);
}
tbody tr.project {
  background: var(--bg-muted);
}
tbody tr.project:hover {
  background: var(--bg-hover);
}
.compose-tree td.tree-cell {
  overflow: visible;
  max-width: none;
}
.compose-tree td.tree-cell .name-cell {
  max-width: 100%;
}
.name-cell,
.copy-line {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  max-width: 100%;
}
.name-cell strong,
.copy-line .clip,
.copy-line strong,
.copy-line small {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.copy-mini {
  position: relative;
  z-index: 0;
  opacity: 0.55;
  flex: none;
}
tr:hover .copy-mini,
.copy-mini:hover,
.detail-title .copy-mini {
  opacity: 1;
}
.name-cell small {
  color: var(--text-muted);
  font-weight: 500;
}
.twisty {
  color: var(--text);
}
.tree-name {
  display: inline-flex;
  align-items: center;
  min-width: 0;
  padding-left: 10px;
}
.tree-branch {
  position: relative;
  width: 22px;
  height: 40px;
  flex-shrink: 0;
}
.tree-branch::before {
  content: "";
  position: absolute;
  left: 10px;
  top: 0;
  bottom: 0;
  width: 1px;
  background: var(--border);
}
.tree-branch::after {
  content: "";
  position: absolute;
  left: 10px;
  top: 50%;
  width: 12px;
  height: 1px;
  background: var(--border);
}
.child.last .tree-branch::before {
  bottom: 50%;
}
.child-name {
  padding-left: 4px;
}
tbody tr.clickable {
  cursor: pointer;
}
td.empty {
  display: table-cell;
  color: var(--text-muted);
  text-align: center;
  cursor: default;
}
.actions {
  width: 120px;
  max-width: 120px;
  text-align: right;
}
.icon-btn,
.back {
  width: 24px;
  height: 24px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: var(--text-muted);
  display: inline-grid;
  place-items: center;
  vertical-align: middle;
}
.icon-btn:hover,
.back:hover {
  background: var(--bg-active);
  color: var(--text);
}
.icon-btn.danger:hover {
  color: var(--danger);
}
.dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
  background: var(--text-muted);
}
.dot.running {
  background: #2eaa4f;
}
.detail-title {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}
.detail-title small {
  color: var(--text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
}
.detail-ops {
  display: flex;
  gap: 6px;
}
.detail-tabs {
  display: flex;
  gap: 4px;
  padding: 8px 12px 0;
}
.detail-tabs button {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border: 0;
  background: transparent;
  color: var(--text-muted);
  padding: 8px 10px;
  border-bottom: 2px solid transparent;
}
.detail-tabs button.active {
  color: var(--text);
  border-bottom-color: var(--text);
}
.detail-tabs .copy-btn {
  margin-left: auto;
}
.pane {
  height: 100%;
  min-height: 0;
  margin: 0;
  padding: 12px;
  overflow: auto;
  font-size: 12px;
  line-height: 1.55;
  white-space: pre-wrap;
  background: var(--bg);
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  user-select: text;
  -webkit-user-select: text;
  cursor: text;
}
.pane :deep(.log-time) { color: #6e6e73; }
.pane :deep(.log-method) { color: #0550ae; font-weight: 600; }
.pane :deep(.log-path) { color: #0a3069; }
.pane :deep(.log-2xx) { color: #1a7f37; font-weight: 600; }
.pane :deep(.log-4xx) { color: #9a6700; font-weight: 600; }
.pane :deep(.log-5xx) { color: #cf222e; font-weight: 600; }
.pane :deep(.log-level) { font-weight: 600; }
.pane :deep(.log-debug),
.pane :deep(.log-trace) { color: #6e6e73; }
.pane :deep(.log-info) { color: #0550ae; }
.pane :deep(.log-warn),
.pane :deep(.log-warning) { color: #9a6700; }
.pane :deep(.log-error),
.pane :deep(.log-fatal),
.pane :deep(.log-panic) { color: #cf222e; }
.error {
  margin: 0;
  padding: 8px 12px;
  color: var(--danger);
  font-size: 12px;
}
</style>
