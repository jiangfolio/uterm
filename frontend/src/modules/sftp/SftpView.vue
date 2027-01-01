<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from "vue";
import { Events } from "@wailsio/runtime";
import { ArrowLeft, ArrowRight, ArrowUpDown, Eye, EyeOff, File, Folder, RefreshCw, Search, Server } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import ContextMenu from "@/components/ContextMenu.vue";
import { sftpApi } from "@/services/api";
import { translateError } from "@/services/errors";
import { confirmDialog, openFileEditor, pickHost, promptDialog } from "@/services/dialog";
import { onPanelShow, revealCurrentWindow } from "@/services/panel";
import { useHostsStore } from "@/stores/hosts";
import { useSettingsStore } from "@/stores/settings";
import { useTransferStore } from "@/stores/transfer";
import { useWindowStore } from "@/stores/window";
import { getPref, loadPrefs, setPref } from "@/services/prefs";
import type { FileEntry } from "@/types/models";

const props = defineProps({
  hostId: { type: String, default: "" },
});

const hosts = useHostsStore();
const settings = useSettingsStore();
const win = useWindowStore();
const transfer = useTransferStore();
const showLocalHidden = ref(readHiddenPref("local"));
const showRemoteHidden = ref(readHiddenPref("remote"));
const { t } = useI18n();
const localPath = ref("");
const remotePath = ref("");
const localHist = ref<string[]>([]);
const remoteHist = ref<string[]>([]);
const localHistIndex = ref(-1);
const remoteHistIndex = ref(-1);
const localFilter = ref("");
const remoteFilter = ref("");
const localFiles = ref<FileEntry[]>([]);
const remoteFiles = ref<FileEntry[]>([]);
const localError = ref("");
const remoteError = ref("");
const localLoading = ref(true);
const remoteLoading = ref(false);
const remoteConnecting = ref(false);
const clientId = ref("");
const selectedHost = ref("");
const menu = ref<any>(null);
const selectedLocal = ref<string[]>([]);
const selectedRemote = ref<string[]>([]);
const localAnchor = ref("");
const remoteAnchor = ref("");
const splitEl = ref<HTMLElement | null>(null);
const splitRatio = ref(readSplitRatio());
const splitting = ref(false);
let stopSplit: (() => void) | null = null;
let offConnect: (() => void) | null = null;
let offShow: (() => void) | null = null;
let offDrop: (() => void) | null = null;
let connectSeq = 0;
let localSeq = 0;
let remoteSeq = 0;
let doneTransfers = 0;

/** 读取上次保存的左右分栏比例。 */
function readSplitRatio() {
  const raw = Number(getPref("uterm.sftp.split"));
  if (!Number.isFinite(raw)) {
    return 0.5;
  }
  return Math.min(0.8, Math.max(0.2, raw));
}

/** 读取某一侧隐藏文件开关；没有独立记录时回落到旧的统一开关。 */
function readHiddenPref(side: "local" | "remote") {
  const specific = getPref(`uterm.sftp.show_hidden_${side}`);
  if (specific !== "") {
    return specific === "1";
  }
  return getPref("uterm.sftp.show_hidden") === "1";
}

/** 开始拖动分栏。 */
function startSplit(event: PointerEvent) {
  // 1. 只响应左键，记录拖动态并捕获指针
  // 2. 按容器宽度换算左右比例，限制在 20%～80%
  // 3. 松开后写入本地，刷新后保持
  if (event.button !== 0) {
    return;
  }
  event.preventDefault();
  stopSplit?.();
  splitting.value = true;
  const target = event.currentTarget as HTMLElement;
  target.setPointerCapture(event.pointerId);
  const onMove = (moveEvent: PointerEvent) => {
    const box = splitEl.value?.getBoundingClientRect();
    if (!box || box.width <= 0) {
      return;
    }
    const next = (moveEvent.clientX - box.left) / box.width;
    splitRatio.value = Math.min(0.8, Math.max(0.2, next));
  };
  const onUp = () => {
    splitting.value = false;
    void setPref("uterm.sftp.split", String(splitRatio.value));
    target.removeEventListener("pointermove", onMove);
    target.removeEventListener("pointerup", onUp);
    target.removeEventListener("pointercancel", onUp);
    stopSplit = null;
  };
  stopSplit = onUp;
  target.addEventListener("pointermove", onMove);
  target.addEventListener("pointerup", onUp);
  target.addEventListener("pointercancel", onUp);
}

/** 双击分隔条恢复对半分栏。 */
function resetSplit() {
  splitRatio.value = 0.5;
  void setPref("uterm.sftp.split", "0.5");
}

const localShown = () =>
  localFiles.value.filter((item) => item.name.toLowerCase().includes(localFilter.value.toLowerCase()));
const remoteShown = () =>
  remoteFiles.value.filter((item) => item.name.toLowerCase().includes(remoteFilter.value.toLowerCase()));

/** 按当前可见列表统计文件夹和文件数量。 */
function statsText(items: FileEntry[]) {
  const folders = items.filter((item) => item.is_dir).length;
  return t("sftp.stats", { folders: String(folders), files: String(items.length - folders) });
}

/** 本地状态栏：加载中、错误或目录统计。 */
function localStatusText() {
  if (localLoading.value) {
    return t("sftp.loading");
  }
  if (localError.value) {
    return localError.value;
  }
  return statsText(localShown());
}

/** 远端状态栏：连接中、加载中、未连接、错误或目录统计。 */
function remoteStatusText() {
  if (remoteConnecting.value) {
    return t("sftp.connecting");
  }
  if (!clientId.value) {
    return t("sftp.disconnected");
  }
  if (remoteLoading.value) {
    return t("sftp.loading");
  }
  if (remoteError.value) {
    return remoteError.value;
  }
  return statsText(remoteShown());
}

/** 传输中心收起且仍有任务时，状态栏改显示汇总进度。 */
function showCollapsedProgress() {
  return !transfer.open && transfer.liveJobs.length > 0;
}

/** 收起态状态栏文案：校验中或进行中的任务数与百分比。 */
function collapsedProgressText() {
  if (transfer.verifying) {
    return t("sftp.verifying");
  }
  return t("sftp.transferProgress", {
    count: String(transfer.liveJobs.length),
    percent: String(transfer.livePercent),
  });
}

/** 把新路径写入浏览历史，相同路径不重复记账。 */
function rememberPath(stack: string[], index: number, path: string) {
  if (!path || stack[index] === path) {
    return { stack, index };
  }
  const next = stack.slice(0, index + 1);
  next.push(path);
  return { stack: next, index: next.length - 1 };
}

async function loadLocal(path?: string, remember = true) {
  // 1. 记下本次请求序号，立刻进入加载态，避免目录切换看起来像卡住
  // 2. 解析目标路径并列出目录；过期响应直接丢弃
  // 3. 失败时清空列表并显示错误；成功后再写入浏览历史
  const seq = ++localSeq;
  localLoading.value = true;
  try {
    const next = path || localPath.value || (await sftpApi.LocalHome());
    if (seq !== localSeq) {
      return;
    }
    localPath.value = next;
    const list = ((await sftpApi.ListLocal(localPath.value, showLocalHidden.value)) || []) as FileEntry[];
    if (seq !== localSeq) {
      return;
    }
    localFiles.value = list;
    localError.value = "";
    if (remember) {
      const hist = rememberPath(localHist.value, localHistIndex.value, next);
      localHist.value = hist.stack;
      localHistIndex.value = hist.index;
    }
  } catch (err: any) {
    if (seq !== localSeq) {
      return;
    }
    localFiles.value = [];
    localError.value = err?.message || t("sftp.pathMissing");
  } finally {
    if (seq === localSeq) {
      localLoading.value = false;
    }
  }
}

async function goLocal(delta: number) {
  const next = localHistIndex.value + delta;
  if (next < 0 || next >= localHist.value.length) {
    return;
  }
  localHistIndex.value = next;
  await loadLocal(localHist.value[next], false);
}

async function chooseHost() {
  const hostId = await pickHost(t("sftp.selectHost"));
  if (hostId) {
    await connectHost(hostId);
  }
}

async function disconnectRemote() {
  connectSeq += 1;
  remoteSeq += 1;
  selectedHost.value = "";
  remoteFiles.value = [];
  remoteError.value = "";
  remotePath.value = "";
  remoteConnecting.value = false;
  remoteLoading.value = false;
  if (!clientId.value) {
    return;
  }
  const current = clientId.value;
  clientId.value = "";
  await sftpApi.CloseRemote(current);
}

async function connectHost(hostId: string) {
  // 1. 记下本次连接序号，避免切主机后旧结果回写
  // 2. 先关掉当前远端连接再打开新主机
  // 3. 仅当序号仍是最新时写入客户端和目录
  if (!hostId) {
    await disconnectRemote();
    return;
  }
  const seq = ++connectSeq;
  selectedHost.value = hostId;
  remoteConnecting.value = true;
  remoteLoading.value = true;
  remoteError.value = "";
  remoteFiles.value = [];
  if (clientId.value) {
    const current = clientId.value;
    clientId.value = "";
    await sftpApi.CloseRemote(current);
  }
  try {
    const opened = await sftpApi.OpenRemote(hostId, win.windowId);
    if (seq !== connectSeq) {
      await sftpApi.CloseRemote(opened);
      return;
    }
    clientId.value = opened;
    remotePath.value = await sftpApi.RemoteHome(clientId.value);
    remoteHist.value = [];
    remoteHistIndex.value = -1;
    await loadRemote();
  } catch (err: any) {
    if (seq === connectSeq) {
      win.showToast(err?.message || t("sftp.connectFailed"));
    }
  } finally {
    if (seq === connectSeq) {
      remoteConnecting.value = false;
    }
  }
}

async function loadRemote(path?: string, remember = true) {
  // 1. 未连接时直接返回
  // 2. 记下本次请求序号并进入加载态，过期响应不得覆盖新目录
  // 3. 失败时清空列表并显示错误；成功后再写入浏览历史
  if (!clientId.value) {
    return;
  }
  const seq = ++remoteSeq;
  const currentClient = clientId.value;
  remoteLoading.value = true;
  try {
    const next = path || remotePath.value;
    remotePath.value = next;
    const list = ((await sftpApi.ListRemote(currentClient, remotePath.value, showRemoteHidden.value)) || []) as FileEntry[];
    if (seq !== remoteSeq || currentClient !== clientId.value) {
      return;
    }
    remoteFiles.value = list;
    remoteError.value = "";
    if (remember) {
      const hist = rememberPath(remoteHist.value, remoteHistIndex.value, next);
      remoteHist.value = hist.stack;
      remoteHistIndex.value = hist.index;
    }
  } catch (err: any) {
    if (seq !== remoteSeq || currentClient !== clientId.value) {
      return;
    }
    remoteFiles.value = [];
    remoteError.value = err?.message || t("sftp.pathMissing");
  } finally {
    if (seq === remoteSeq) {
      remoteLoading.value = false;
    }
  }
}

async function goRemote(delta: number) {
  const next = remoteHistIndex.value + delta;
  if (next < 0 || next >= remoteHist.value.length) {
    return;
  }
  remoteHistIndex.value = next;
  await loadRemote(remoteHist.value[next], false);
}

function joinPath(base: string, name: string, remote: boolean) {
  if (remote) {
    return `${base.replace(/\/$/, "")}/${name}`;
  }
  return `${base.replace(/[\\/]$/, "")}/${name}`;
}

async function openEntry(entry: FileEntry, remote: boolean) {
  if (entry.is_dir) {
    if (remote) {
      await loadRemote(entry.path);
    } else {
      await loadLocal(entry.path);
    }
    return;
  }
  await editEntry(entry, remote);
}

/** 打开在线编辑窗口。 */
async function editEntry(entry: FileEntry, remote: boolean) {
  if (!entry || entry.is_dir) {
    return;
  }
  if (remote && !clientId.value) {
    return;
  }
  await openFileEditor(
    {
      remote,
      client_id: remote ? clientId.value : "",
      path: entry.path,
      name: entry.name,
    },
    t("sftp.editFile", { name: entry.name }),
  );
}

/** 切换本地隐藏文件显示，只刷新本地面板。 */
async function toggleLocalHidden() {
  // 1. 翻转本地开关并单独持久化
  // 2. 只重载本地目录，不影响远端
  showLocalHidden.value = !showLocalHidden.value;
  void setPref("uterm.sftp.show_hidden_local", showLocalHidden.value ? "1" : "0");
  await loadLocal();
}

/** 切换远端隐藏文件显示，只刷新远端面板。 */
async function toggleRemoteHidden() {
  // 1. 翻转远端开关并单独持久化
  // 2. 已连接时只重载远端目录
  showRemoteHidden.value = !showRemoteHidden.value;
  void setPref("uterm.sftp.show_hidden_remote", showRemoteHidden.value ? "1" : "0");
  if (clientId.value) {
    await loadRemote();
  }
}

function selectedPaths(remote: boolean) {
  return remote ? selectedRemote.value : selectedLocal.value;
}

function isSelected(path: string, remote: boolean) {
  return selectedPaths(remote).includes(path);
}

/** 单击选中，Ctrl/Cmd 切换，Shift 连选。 */
function selectEntry(event: MouseEvent, entry: FileEntry, remote: boolean) {
  // 1. 取出当前栏可见列表和已选集合
  // 2. Shift 从锚点连选，Ctrl/Cmd 切换单项，否则只选当前行
  // 3. 记下锚点供下次连选
  const shown = remote ? remoteShown() : localShown();
  const current = selectedPaths(remote);
  const anchor = remote ? remoteAnchor.value : localAnchor.value;
  let next = [entry.path];
  if (event.shiftKey && anchor) {
    const from = shown.findIndex((item) => item.path === anchor);
    const to = shown.findIndex((item) => item.path === entry.path);
    if (from >= 0 && to >= 0) {
      const start = Math.min(from, to);
      const end = Math.max(from, to);
      next = shown.slice(start, end + 1).map((item) => item.path);
    }
  } else if (event.ctrlKey || event.metaKey) {
    next = current.includes(entry.path) ? current.filter((path) => path !== entry.path) : [...current, entry.path];
  }
  if (remote) {
    selectedRemote.value = next;
    remoteAnchor.value = entry.path;
  } else {
    selectedLocal.value = next;
    localAnchor.value = entry.path;
  }
}

function transferTargets(entry: FileEntry, remote: boolean) {
  const selected = selectedPaths(remote);
  if (selected.includes(entry.path) && selected.length) {
    return selected;
  }
  return [entry.path];
}

function openMenu(event: MouseEvent, entry: FileEntry | null, remote: boolean) {
  if (entry && !isSelected(entry.path, remote)) {
    if (remote) {
      selectedRemote.value = [entry.path];
      remoteAnchor.value = entry.path;
    } else {
      selectedLocal.value = [entry.path];
      localAnchor.value = entry.path;
    }
  }
  menu.value = { x: event.clientX, y: event.clientY, entry, remote };
}

/** 处理系统拖入：远端栏上传，本地栏导入到当前目录。 */
async function onFilesDropped(ev: any) {
  // 1. 解析拖入路径和落点栏
  // 2. 远端未连接时拒绝上传
  // 3. 按落点批量入队
  const data = eventData(ev) || {};
  const files = Array.isArray(data.files) ? data.files.map((item: any) => String(item || "")).filter(Boolean) : [];
  const target = String(data.target || "");
  if (!files.length) {
    return;
  }
  try {
    if (target === "sftp-remote") {
      if (!clientId.value) {
        win.showToast(t("sftp.dropNeedHost"));
        return;
      }
      await sftpApi.EnqueueUploads(clientId.value, files, remotePath.value);
      win.showToast(t("transfer.queued"));
      return;
    }
    if (target === "sftp-local" || !target) {
      await sftpApi.EnqueueImports(files, localPath.value);
      win.showToast(t("transfer.queued"));
    }
  } catch (err: any) {
    win.showToast(translateError(err?.message || "", t("sftp.actionFailed")));
  }
}

function onPaneKey(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.key.toLowerCase() !== "a") {
    return;
  }
  const target = event.target as HTMLElement | null;
  if (target && (target.tagName === "INPUT" || target.tagName === "TEXTAREA")) {
    return;
  }
  event.preventDefault();
  selectedLocal.value = localShown().map((item) => item.path);
  selectedRemote.value = remoteShown().map((item) => item.path);
}

const menuItems = () => {
  if (!menu.value?.entry) {
    return [
      { id: "refresh", label: t("sftp.refresh") },
      { id: "mkdir", label: t("sftp.mkdir") },
    ];
  }
  return [
    ...(menu.value.entry?.is_dir ? [] : [{ id: "edit", label: t("sftp.edit") }]),
    { id: "copy", label: t("sftp.copyPath") },
    { id: "rename", label: t("sftp.rename") },
    { id: "delete", label: t("sftp.delete"), danger: true },
    { id: "refresh", label: t("sftp.refresh") },
    { id: "mkdir", label: t("sftp.mkdir") },
    ...(menu.value.remote ? [{ id: "download", label: t("sftp.download") }] : [{ id: "upload", label: t("sftp.upload") }]),
  ];
};

async function onMenu(action: string) {
  // 1. 取出当前右键目标后关闭菜单
  // 2. 空白处只处理刷新和新建文件夹
  // 3. 文件行再处理复制、重命名、删除和传输
  const current = menu.value;
  menu.value = null;
  if (!current) {
    return;
  }
  const { entry, remote } = current;
  try {
    if (action === "refresh") {
      remote ? await loadRemote() : await loadLocal();
    } else if (action === "mkdir") {
      const name = await promptDialog(t("sftp.folderName"), t("sftp.mkdir"));
      if (!name) return;
      const target = joinPath(remote ? remotePath.value : localPath.value, name, remote);
      remote ? await sftpApi.MkdirRemote(clientId.value, target) : await sftpApi.MkdirLocal(target);
      remote ? await loadRemote() : await loadLocal();
    } else if (!entry) {
      return;
    } else if (action === "edit") {
      await editEntry(entry, remote);
    } else if (action === "rename") {
      const name = await promptDialog(t("sftp.newName"), entry.name);
      if (!name) return;
      const target = joinPath(remote ? remotePath.value : localPath.value, name, remote);
      remote ? await sftpApi.RenameRemote(clientId.value, entry.path, target) : await sftpApi.RenameLocal(entry.path, target);
      remote ? await loadRemote() : await loadLocal();
    } else if (action === "delete") {
      if (!(await confirmDialog(t("sftp.delete"), t("sftp.deleteConfirm", { name: entry.name }), true))) return;
      remote ? await sftpApi.RemoveRemote(clientId.value, entry.path) : await sftpApi.RemoveLocal(entry.path);
      remote ? await loadRemote() : await loadLocal();
    } else if (action === "copy") {
      await navigator.clipboard.writeText(entry.path);
      win.showToast(t("sftp.copied"));
    } else if (action === "upload" && !remote && clientId.value) {
      await sftpApi.EnqueueUploads(clientId.value, transferTargets(entry, false), remotePath.value);
      win.showToast(t("transfer.queued"));
    } else if (action === "download" && remote) {
      await sftpApi.EnqueueDownloads(clientId.value, transferTargets(entry, true), localPath.value);
      win.showToast(t("transfer.queued"));
    }
  } catch (err: any) {
    win.showToast(translateError(err?.message || "", t("sftp.actionFailed")));
  }
}

const offTransfer = Events.On("sftp:transfer", (ev: any) => {
  const jobs = Array.isArray(ev?.data) ? ev.data : Array.isArray(ev) ? ev : [];
  const done = jobs.filter((item: any) => item?.status === "done").length;
  if (done > doneTransfers) {
    void loadLocal(localPath.value, false);
    if (clientId.value) {
      void loadRemote(remotePath.value, false);
    }
  }
  doneTransfers = done;
});

onMounted(async () => {
  // 1. 独立窗口先加载外观和窗口信息，再拉主机与本地目录
  // 2. 终端底栏或独立窗口带主机 ID 时自动连接
  // 3. 独立窗口已打开时监听后续指定主机的连接请求，内容就绪后显示窗口
  const params = new URLSearchParams(window.location.search);
  const isPanel = params.get("panel") === "sftp";
  if (isPanel) {
    await loadPrefs(true);
    await Promise.all([settings.load(), win.bootstrapPanel(), hosts.load()]);
    splitRatio.value = readSplitRatio();
    showLocalHidden.value = readHiddenPref("local");
    showRemoteHidden.value = readHiddenPref("remote");
  } else {
    await hosts.load();
  }
  transfer.listen();
  offDrop = Events.On("files-dropped", (ev: any) => {
    void onFilesDropped(ev);
  });
  window.addEventListener("keydown", onPaneKey);
  await loadLocal();
  const hostId = String(props.hostId || (isPanel ? params.get("host_id") || "" : ""));
  if (!isPanel) {
    if (hostId) {
      await connectHost(hostId);
    }
    return;
  }
  await revealCurrentWindow();
  offConnect = Events.On("sftp:connect", (ev: any) => {
    const id = String(eventData(ev) || "");
    if (id) {
      void connectHost(id);
    }
  });
  offShow = onPanelShow((name) => {
    if (!name || name === "sftp") {
      void hosts.load();
    }
  });
  if (hostId) {
    await connectHost(hostId);
  }
});

watch(
  () => props.hostId,
  (hostId) => {
    void connectHost(String(hostId || ""));
  },
);

/** 兼容 Wails 事件回调里 data 直接给出或包一层的两种形态。 */
function eventData(ev: any) {
  if (ev && typeof ev === "object" && "data" in ev) {
    return ev.data;
  }
  return ev;
}

onUnmounted(() => {
  offTransfer();
  offConnect?.();
  offShow?.();
  offDrop?.();
  window.removeEventListener("keydown", onPaneKey);
  stopSplit?.();
  connectSeq += 1;
  if (clientId.value) {
    sftpApi.CloseRemote(clientId.value);
  }
});
</script>

<template>
  <div
    ref="splitEl"
    class="sftp"
    :class="{ splitting }"
    :style="{ gridTemplateColumns: `${splitRatio}fr 1px ${1 - splitRatio}fr` }"
  >
    <section id="sftp-local" class="pane" data-file-drop-target="sftp-local">
      <header>
        <strong>{{ t("sftp.local") }}</strong>
        <UiInput v-model="localFilter" :placeholder="t('sftp.filter')" />
        <UiButton icon :title="t('sftp.filter')" @click="localFilter = localFilter.trim()">
          <UiIcon :icon="Search" :size="15" />
        </UiButton>
        <div class="tools">
          <UiButton icon :title="showLocalHidden ? t('sftp.hideHidden') : t('sftp.showHidden')" @click="toggleLocalHidden">
            <UiIcon :icon="showLocalHidden ? Eye : EyeOff" :size="15" />
          </UiButton>
          <UiButton icon :title="t('sftp.refresh')" @click="loadLocal()">
            <UiIcon :icon="RefreshCw" :size="15" />
          </UiButton>
          <UiButton icon :title="t('sftp.transferCenter')" @click="transfer.show()">
            <UiIcon :icon="ArrowUpDown" :size="15" />
          </UiButton>
        </div>
      </header>
      <div class="nav">
        <UiButton icon :disabled="localHistIndex <= 0" :title="t('sftp.back')" @click="goLocal(-1)">
          <UiIcon :icon="ArrowLeft" :size="15" />
        </UiButton>
        <UiButton icon :disabled="localHistIndex >= localHist.length - 1" :title="t('sftp.forward')" @click="goLocal(1)">
          <UiIcon :icon="ArrowRight" :size="15" />
        </UiButton>
        <UiInput
          class="path"
          :model-value="localPath"
          @update:model-value="localPath = $event"
          @keyup.enter="loadLocal(localPath)"
        />
      </div>
      <div class="body">
        <div v-if="localError && !localLoading" class="list-error">{{ localError }}</div>
        <div v-else class="list" :class="{ dim: localLoading && localFiles.length }" data-file-drop-target="sftp-local" @contextmenu.prevent="openMenu($event, null, false)">
          <table>
            <colgroup>
              <col class="col-name" />
              <col class="col-time" />
              <col class="col-size" />
              <col class="col-kind" />
            </colgroup>
            <thead>
              <tr><th>{{ t("sftp.name") }}</th><th>{{ t("sftp.modified") }}</th><th>{{ t("sftp.size") }}</th><th>{{ t("sftp.kind") }}</th></tr>
            </thead>
            <tbody>
              <tr
                v-for="item in localShown()"
                :key="item.path"
                :class="{ selected: isSelected(item.path, false) }"
                @click="selectEntry($event, item, false)"
                @dblclick="openEntry(item, false)"
                @contextmenu.prevent.stop="openMenu($event, item, false)"
              >
                <td class="name"><span class="name-inner"><UiIcon :icon="item.is_dir ? Folder : File" :size="14" /><span class="name-text">{{ item.name }}</span></span></td>
                <td class="time">{{ item.mod_time || "--" }}</td>
                <td class="size">{{ item.is_dir ? "--" : item.size }}</td>
                <td class="kind">{{ item.is_dir ? t("sftp.folder") : t("sftp.file") }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <!-- 进入目录或首次打开时盖一层加载，避免列表突然跳出 -->
        <div v-if="localLoading" class="list-loading">
          <span class="spinner" />
          <span>{{ t("sftp.loading") }}</span>
        </div>
      </div>
      <footer
        class="status"
        :class="{ busy: localLoading || showCollapsedProgress(), progress: showCollapsedProgress() }"
        @click="showCollapsedProgress() && transfer.show()"
      >
        <template v-if="showCollapsedProgress()">
          <span class="status-text">{{ collapsedProgressText() }}</span>
          <span class="bar" aria-hidden="true"><i :style="{ width: `${transfer.livePercent}%` }" /></span>
        </template>
        <template v-else>{{ localStatusText() }}</template>
      </footer>
    </section>
    <div
      class="splitter"
      role="separator"
      aria-orientation="vertical"
      :title="t('sftp.splitHint')"
      @pointerdown="startSplit"
      @dblclick="resetSplit"
    />
    <section id="sftp-remote" class="pane remote" data-file-drop-target="sftp-remote">
      <header>
        <strong>{{ t("sftp.remote") }}</strong>
        <UiInput v-model="remoteFilter" :placeholder="t('sftp.filter')" />
        <UiButton icon :disabled="!clientId" :title="t('sftp.filter')" @click="remoteFilter = remoteFilter.trim()">
          <UiIcon :icon="Search" :size="15" />
        </UiButton>
        <div class="tools">
          <UiButton icon :title="showRemoteHidden ? t('sftp.hideHidden') : t('sftp.showHidden')" @click="toggleRemoteHidden">
            <UiIcon :icon="showRemoteHidden ? Eye : EyeOff" :size="15" />
          </UiButton>
          <UiButton icon :title="t('sftp.selectHost')" @click="chooseHost">
            <UiIcon :icon="Server" :size="15" />
          </UiButton>
          <UiButton icon :disabled="!clientId" :title="t('sftp.refresh')" @click="loadRemote()">
            <UiIcon :icon="RefreshCw" :size="15" />
          </UiButton>
          <UiButton icon :title="t('sftp.transferCenter')" @click="transfer.show()">
            <UiIcon :icon="ArrowUpDown" :size="15" />
          </UiButton>
        </div>
      </header>
      <div v-if="!clientId && !remoteConnecting" class="empty">
        <p>{{ t("sftp.emptyTitle") }}</p>
        <p>{{ t("sftp.emptyHint") }}</p>
        <UiButton variant="primary" icon :title="t('sftp.selectHost')" @click="chooseHost">
          <UiIcon :icon="Server" :size="16" />
        </UiButton>
      </div>
      <template v-else>
        <div class="nav">
          <UiButton icon :disabled="remoteHistIndex <= 0" :title="t('sftp.back')" @click="goRemote(-1)">
            <UiIcon :icon="ArrowLeft" :size="15" />
          </UiButton>
          <UiButton icon :disabled="remoteHistIndex >= remoteHist.length - 1" :title="t('sftp.forward')" @click="goRemote(1)">
            <UiIcon :icon="ArrowRight" :size="15" />
          </UiButton>
          <UiInput
            class="path"
            :model-value="remotePath"
            @update:model-value="remotePath = $event"
            @keyup.enter="loadRemote(remotePath)"
          />
        </div>
        <div class="body">
          <div v-if="remoteError && !remoteLoading && !remoteConnecting" class="list-error">{{ remoteError }}</div>
          <div v-else class="list" :class="{ dim: (remoteLoading || remoteConnecting) && remoteFiles.length }" data-file-drop-target="sftp-remote" @contextmenu.prevent="openMenu($event, null, true)">
            <table>
              <colgroup>
                <col class="col-name" />
                <col class="col-time" />
                <col class="col-size" />
                <col class="col-kind" />
              </colgroup>
              <thead>
                <tr><th>{{ t("sftp.name") }}</th><th>{{ t("sftp.modified") }}</th><th>{{ t("sftp.size") }}</th><th>{{ t("sftp.kind") }}</th></tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in remoteShown()"
                  :key="item.path"
                  :class="{ selected: isSelected(item.path, true) }"
                  @click="selectEntry($event, item, true)"
                  @dblclick="openEntry(item, true)"
                  @contextmenu.prevent.stop="openMenu($event, item, true)"
                >
                  <td class="name"><span class="name-inner"><UiIcon :icon="item.is_dir ? Folder : File" :size="14" /><span class="name-text">{{ item.name }}</span></span></td>
                  <td class="time">{{ item.mod_time || "--" }}</td>
                  <td class="size">{{ item.is_dir ? "--" : item.size }}</td>
                  <td class="kind">{{ item.is_dir ? t("sftp.folder") : t("sftp.file") }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <!-- 连接或列目录时显示加载，慢请求也能看到反馈 -->
          <div v-if="remoteConnecting || remoteLoading" class="list-loading">
            <span class="spinner" />
            <span>{{ remoteConnecting ? t("sftp.connecting") : t("sftp.loading") }}</span>
          </div>
        </div>
      </template>
      <footer
        class="status"
        :class="{ busy: remoteConnecting || remoteLoading || showCollapsedProgress(), progress: showCollapsedProgress() }"
        @click="showCollapsedProgress() && transfer.show()"
      >
        <template v-if="showCollapsedProgress()">
          <span class="status-text">{{ collapsedProgressText() }}</span>
          <span class="bar" aria-hidden="true"><i :style="{ width: `${transfer.livePercent}%` }" /></span>
        </template>
        <template v-else>{{ remoteStatusText() }}</template>
      </footer>
    </section>
    <ContextMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems()"
      @close="menu = null"
      @select="onMenu"
    />
  </div>
</template>

<style scoped lang="scss">
.sftp {
  height: 100%;
  min-height: 0;
  display: grid;
  grid-template-rows: minmax(0, 1fr);
  position: relative;
  background: var(--bg-elevated);
}
.sftp.splitting {
  cursor: col-resize;
  user-select: none;
}
.pane {
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
}
.splitter {
  width: 1px;
  cursor: col-resize;
  touch-action: none;
  background: var(--border);
  position: relative;
}
.splitter::after {
  content: "";
  position: absolute;
  inset: 0 -4px;
}
.splitter:hover,
.sftp.splitting .splitter {
  background: var(--accent);
}
header {
  display: flex;
  gap: 6px;
  align-items: center;
  padding: 10px 10px 8px;
  flex-shrink: 0;
}
header :deep(.ui-input) {
  flex: 1;
  min-width: 0;
  height: 32px;
  line-height: 30px;
}
.nav :deep(.ui-input) {
  height: 32px;
  line-height: 30px;
}
.tools {
  display: flex;
  gap: 6px;
  flex-shrink: 0;
}
.nav {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 10px 8px;
  flex-shrink: 0;
}
.path {
  flex: 1;
  min-width: 0;
  color: var(--text-muted);
  font-size: 12px;
}
.body {
  flex: 1;
  min-height: 0;
  position: relative;
  display: flex;
  flex-direction: column;
}
.list {
  flex: 1;
  min-height: 0;
  overflow: auto;
}
.list.dim {
  opacity: 0.45;
}
.pane.file-drop-target-active,
.list.file-drop-target-active {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}
.list-loading {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  color: var(--text-muted);
  font-size: 12px;
  background: color-mix(in srgb, var(--bg-elevated) 72%, transparent);
  pointer-events: none;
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
.status {
  flex-shrink: 0;
  height: 26px;
  display: flex;
  align-items: center;
  padding: 0 10px;
  border-top: 1px solid var(--border);
  color: var(--text-muted);
  font-size: 12px;
  background: var(--bg);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status.busy {
  color: var(--text);
}
.status.progress {
  gap: 8px;
  cursor: pointer;
}
.status-text {
  flex: none;
  max-width: 52%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.status .bar {
  flex: 1;
  min-width: 48px;
  height: 4px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--bg-muted);
}
.status .bar i {
  display: block;
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
}
.list-error {
  flex: 1;
  min-height: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  color: var(--danger);
  text-align: center;
}
table {
  width: 100%;
  border-collapse: collapse;
  table-layout: fixed;
  font-size: 13px;
}
.col-name { width: auto; }
.col-time { width: 128px; }
.col-size { width: 64px; }
.col-kind { width: 68px; }
thead th {
  position: sticky;
  top: 0;
  background: var(--bg-elevated);
  z-index: 1;
}
th, td {
  text-align: left;
  padding: 7px 8px;
  border-bottom: 1px solid var(--border);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
tbody tr:hover {
  background: var(--bg-hover);
}
tbody tr.selected {
  background: color-mix(in srgb, var(--accent) 14%, var(--bg-elevated));
}
td.name {
  min-width: 0;
  overflow: hidden;
}
.name-inner {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  overflow: hidden;
}
.name-inner :deep(.ui-icon) {
  flex-shrink: 0;
}
.name-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
td.time,
td.size,
td.kind {
  color: var(--text-muted);
}
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  flex: 1;
  min-height: 0;
  color: var(--text-muted);
  text-align: center;
}
.empty p {
  margin: 0;
}
</style>
