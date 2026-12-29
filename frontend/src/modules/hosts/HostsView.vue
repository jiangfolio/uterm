<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { FolderPlus, Pencil, Plus, Search, Upload } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import OsLogo from "@/components/OsLogo.vue";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import ContextMenu from "@/components/ContextMenu.vue";
import { hostsApi, terminalApi } from "@/services/api";
import { confirmDialog, openHostEditor, promptDialog } from "@/services/dialog";
import { useHostsStore } from "@/stores/hosts";
import { useWindowStore } from "@/stores/window";

const hosts = useHostsStore();
const win = useWindowStore();
const { t } = useI18n();
const menu = ref<any>(null);
const selectedGroup = ref("all");

const visibleHosts = computed(() => {
  if (selectedGroup.value === "all") {
    return hosts.hosts;
  }
  if (selectedGroup.value === "") {
    return hosts.hosts.filter((item) => !item.group_id);
  }
  return hosts.hosts.filter((item) => item.group_id === selectedGroup.value);
});

/** 卡片副标题展示协议与登录用户。 */
function hostSubtitle(host: any) {
  return ["ssh", host?.username].filter(Boolean).join(", ");
}

onMounted(() => hosts.load());

async function connect(host: any) {
  try {
    const opened = await terminalApi.OpenSSH(host.id, win.windowId, 80, 24);
    await win.openTerminal(opened);
    await hosts.load();
  } catch (err: any) {
    win.showToast(err?.message || t("hosts.connectFailed"));
  }
}

async function createGroup() {
  const name = await promptDialog(t("hosts.groupPrompt"), t("hosts.newGroup"));
  if (!name) {
    return;
  }
  await hostsApi.CreateGroup(name);
  await hosts.load();
}

async function renameGroup(group: any) {
  const name = await promptDialog(t("hosts.groupPrompt"), group?.name || "");
  if (!name || name === group?.name) {
    return;
  }
  await hostsApi.UpdateGroup(group.id, name);
  await hosts.load();
}

async function deleteGroup(group: any) {
  if (!group?.id) {
    return;
  }
  if (!(await confirmDialog(t("hosts.deleteGroup"), t("hosts.deleteGroupConfirm", { name: group.name }), true))) {
    return;
  }
  await hostsApi.DeleteGroup(group.id);
  if (selectedGroup.value === group.id) {
    selectedGroup.value = "all";
  }
  await hosts.load();
}

async function importConfig() {
  try {
    const count = await hostsApi.ImportSSHConfig();
    win.showToast(t("hosts.imported", { count }));
    await hosts.load();
  } catch (err: any) {
    win.showToast(err?.message || t("hosts.importFailed"));
  }
}

function openMenu(event: MouseEvent, host: any) {
  menu.value = { kind: "host", x: event.clientX, y: event.clientY, host };
}

function openGroupMenu(event: MouseEvent, group: any) {
  menu.value = { kind: "group", x: event.clientX, y: event.clientY, group };
}

const menuItems = computed(() => {
  if (menu.value?.kind === "group") {
    const group = menu.value.group;
    if (!group?.id) {
      return [{ id: "newGroup", label: t("hosts.newGroup") }];
    }
    return [
      { id: "renameGroup", label: t("hosts.renameGroup") },
      { id: "deleteGroup", label: t("hosts.deleteGroup"), danger: true },
    ];
  }
  return [
    { id: "connect", label: t("hosts.connect") },
    { id: "edit", label: t("hosts.edit") },
    { id: "delete", label: t("hosts.delete"), danger: true },
  ];
});

async function onMenu(action: string) {
  // 1. 取出当前右键目标后关闭菜单
  // 2. 分组走重命名/删除/新建
  // 3. 主机走连接/编辑/删除
  const current = menu.value;
  menu.value = null;
  if (!current) {
    return;
  }
  if (current.kind === "group") {
    if (action === "newGroup") {
      await createGroup();
    } else if (action === "renameGroup") {
      await renameGroup(current.group);
    } else if (action === "deleteGroup") {
      await deleteGroup(current.group);
    }
    return;
  }
  const host = current.host;
  if (!host) {
    return;
  }
  if (action === "connect") {
    await connect(host);
  } else if (action === "edit") {
    await openHostEditor({ ...host }, t("hostEditor.edit"));
  } else if (action === "delete") {
    await hostsApi.DeleteHost(host.id);
    await hosts.load();
  }
}
</script>

<template>
  <div class="hosts-page">
    <aside class="sidebar" @contextmenu.prevent="openGroupMenu($event, null)">
      <p class="side-title">{{ t("hosts.groups") }}</p>
      <button
        class="nav"
        :class="{ active: selectedGroup === 'all' }"
        type="button"
        @click="selectedGroup = 'all'"
        @contextmenu.prevent.stop="openGroupMenu($event, null)"
      >
        {{ t("hosts.all") }}
      </button>
      <button
        class="nav"
        :class="{ active: selectedGroup === '' }"
        type="button"
        @click="selectedGroup = ''"
        @contextmenu.prevent.stop="openGroupMenu($event, null)"
      >
        {{ t("hosts.ungrouped") }}
      </button>
      <button
        v-for="group in hosts.groups"
        :key="group.id"
        class="nav"
        :class="{ active: selectedGroup === group.id }"
        type="button"
        @click="selectedGroup = group.id"
        @contextmenu.prevent.stop="openGroupMenu($event, group)"
      >
        {{ group.name }}
      </button>
    </aside>
    <section class="main">
      <div class="toolbar">
        <div class="search">
          <UiIcon :icon="Search" :size="15" />
          <UiInput
            :model-value="hosts.keyword"
            :placeholder="t('hosts.search')"
            @update:model-value="hosts.load($event)"
          />
        </div>
        <UiButton variant="primary" icon :title="t('hosts.newHost')" @click="openHostEditor({}, t('hostEditor.create'))">

          <UiIcon :icon="Plus" :size="16" />
        </UiButton>
        <UiButton icon :title="t('hosts.newGroup')" @click="createGroup">
          <UiIcon :icon="FolderPlus" :size="16" />
        </UiButton>
        <UiButton icon :title="t('hosts.import')" @click="importConfig">
          <UiIcon :icon="Upload" :size="16" />
        </UiButton>
      </div>
      <!-- 空态、加载和错误提示：占满工具栏下方区域并居中 -->
      <p v-if="hosts.loading" class="hint">{{ t("hosts.loading") }}</p>
      <p v-else-if="hosts.error" class="hint">{{ hosts.error }}</p>
      <p v-else-if="!hosts.hosts.length" class="hint">{{ t("hosts.empty") }}</p>
      <p v-else-if="!visibleHosts.length" class="hint">{{ t("hosts.emptyGroup") }}</p>
      <!-- 主机卡片：独立底板 + 边框，系统图标按已保存的 os_id 展示 -->
      <div v-else class="list">
        <article
          v-for="host in visibleHosts"
          :key="host.id"
          class="card"
          @dblclick="connect(host)"
          @contextmenu.prevent="openMenu($event, host)"
        >
          <!-- 未连接过显示通用服务器图标，SSH 探测后换成系统标志 -->
          <OsLogo :os-id="host.os_id" />
          <div class="meta">
            <strong>{{ host.name }}</strong>
            <p>{{ hostSubtitle(host) }}</p>
          </div>
          <button
            class="edit"
            type="button"
            :title="t('hosts.edit')"
            @click.stop="openHostEditor({ ...host }, t('hostEditor.edit'))"
            @dblclick.stop
          >
            <UiIcon :icon="Pencil" :size="15" />
          </button>
        </article>
      </div>
    </section>
    <ContextMenu
      v-if="menu"
      :x="menu.x"
      :y="menu.y"
      :items="menuItems"
      @close="menu = null"
      @select="onMenu"
    />
  </div>
</template>

<style scoped lang="scss">
.hosts-page {
  height: 100%;
  min-height: 0;
  display: flex;
}
.sidebar {
  width: $sidebar-width;
  border-right: 1px solid var(--border);
  background: var(--bg-muted);
  padding: 12px 8px;
  overflow: auto;
}
.side-title {
  margin: 0 8px 10px;
  font-size: 12px;
  color: var(--text-muted);
  letter-spacing: 0.06em;
  text-transform: uppercase;
}
.nav {
  width: 100%;
  text-align: left;
  border: 0;
  background: transparent;
  border-radius: $radius-sm;
  padding: 8px 10px;
  margin-bottom: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.nav:hover {
  background: var(--bg-hover);
}
.nav:active {
  background: var(--bg-press);
}
.nav.active {
  background: var(--bg-active);
  color: var(--accent);
}
.main {
  flex: 1;
  min-width: 0;
  min-height: 0;
  padding: 16px 18px;
  overflow: auto;
  background: var(--bg-muted);
  display: flex;
  flex-direction: column;
}
.toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 16px;
}
.search {
  flex: 1;
  height: 32px;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 10px;
  border: 1px solid var(--border);
  border-radius: $radius-sm;
  background: var(--bg-elevated);
  color: var(--text-muted);
}
.search :deep(.ui-input) {
  border: 0;
  background: transparent;
  box-shadow: none;
  padding-left: 0;
  height: 30px;
}
.list {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 14px;
}
.card {
  display: flex;
  align-items: center;
  gap: 12px;
  min-height: 78px;
  padding: 14px 16px;
  background: #fff;
  border: 1px solid #c9d1d9;
  border-radius: $radius-sm;
  box-shadow: 0 1px 3px rgba(31, 35, 40, 0.06);
  cursor: pointer;
}
.card:hover {
  background: #fff;
  border-color: var(--accent);
  box-shadow: 0 2px 6px rgba(31, 35, 40, 0.08);
}
.meta {
  flex: 1;
  min-width: 0;
}
.meta strong,
.meta p {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.meta p {
  margin: 4px 0 0;
  color: var(--text-muted);
  font-size: 12px;
}
.edit {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: $radius-sm;
  background: transparent;
  color: var(--text);
  display: grid;
  place-items: center;
  opacity: 0;
  flex-shrink: 0;
}
.card:hover .edit,
.card:focus-within .edit {
  opacity: 1;
}
.edit:hover {
  background: color-mix(in srgb, var(--text) 8%, transparent);
}
.edit:active {
  background: color-mix(in srgb, var(--text) 14%, transparent);
}
.hint {
  flex: 1;
  margin: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  text-align: center;
  color: var(--text-muted);
}
</style>
