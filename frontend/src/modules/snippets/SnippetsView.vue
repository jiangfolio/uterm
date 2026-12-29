<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import { Pencil, Plus, ScrollText, Search } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import ContextMenu from "@/components/ContextMenu.vue";
import { snippetApi } from "@/services/api";
import { confirmDialog, openSnippetEditor } from "@/services/dialog";
import { useSnippetsStore } from "@/stores/snippets";
import { useWindowStore } from "@/stores/window";

const snippets = useSnippetsStore();
const win = useWindowStore();
const { t } = useI18n();
const filter = ref("all");
const menu = ref<any>(null);
let offChanged: (() => void) | null = null;

onMounted(() => {
  void snippets.load();
  offChanged = Events.On("snippets:changed", () => snippets.load());
});
onUnmounted(() => {
  offChanged?.();
});

/** 按左侧类型筛选当前可见片段。 */
const visible = computed(() => {
  if (filter.value === "auto") {
    return snippets.visible.filter((item) => item.auto_run !== false);
  }
  if (filter.value === "manual") {
    return snippets.visible.filter((item) => item.auto_run === false);
  }
  return snippets.visible;
});

/** 卡片副标题展示执行方式和命令。 */
function snippetSubtitle(item: any) {
  const kind = item?.auto_run === false ? t("snippet.manualRun") : t("snippet.autoRun");
  return [kind, item?.command].filter(Boolean).join(", ");
}

function openMenu(event: MouseEvent, item: any) {
  menu.value = { x: event.clientX, y: event.clientY, item };
}

const menuItems = computed(() => [
  { id: "edit", label: t("snippet.edit") },
  { id: "delete", label: t("snippet.delete"), danger: true },
]);

/** 右键菜单：编辑或删除当前片段。 */
async function onMenu(action: string) {
  // 1. 取出当前片段后关闭菜单
  // 2. 编辑打开弹窗，删除走确认流程
  const current = menu.value;
  menu.value = null;
  const item = current?.item;
  if (!item) {
    return;
  }
  if (action === "edit") {
    await openSnippetEditor(item, t("snippet.edit"));
  } else if (action === "delete") {
    await removeSnippet(item);
  }
}

/** 删除片段前先确认，成功后刷新列表。 */
async function removeSnippet(item: any) {
  // 1. 没有片段 ID 直接返回
  // 2. 用户确认后删除并刷新
  if (!item?.id) {
    return;
  }
  if (!(await confirmDialog(t("snippet.delete"), t("snippet.deleteConfirm", { name: item.name }), true))) {
    return;
  }
  try {
    await snippetApi.DeleteSnippet(item.id);
    await snippets.load();
  } catch (err: any) {
    win.showToast(err?.message || t("snippet.deleteFailed"));
  }
}
</script>

<template>
  <!-- 脚本片段管理：左侧类型筛选，右侧搜索和卡片网格，布局对齐主机页 -->
  <div class="page">
    <aside class="sidebar">
      <p class="side-title">{{ t("snippet.types") }}</p>
      <button class="nav" :class="{ active: filter === 'all' }" type="button" @click="filter = 'all'">
        {{ t("snippet.all") }}
      </button>
      <button class="nav" :class="{ active: filter === 'auto' }" type="button" @click="filter = 'auto'">
        {{ t("snippet.autoRun") }}
      </button>
      <button class="nav" :class="{ active: filter === 'manual' }" type="button" @click="filter = 'manual'">
        {{ t("snippet.manualRun") }}
      </button>
    </aside>
    <section class="main">
      <div class="toolbar">
        <div class="search">
          <UiIcon :icon="Search" :size="15" />
          <UiInput v-model="snippets.keyword" :placeholder="t('snippet.search')" />
        </div>
        <UiButton variant="primary" icon :title="t('snippet.create')" @click="openSnippetEditor({ auto_run: true }, t('snippet.create'))">
          <UiIcon :icon="Plus" :size="16" />
        </UiButton>
      </div>
      <!-- 空态、加载和错误提示：占满工具栏下方区域并居中 -->
      <p v-if="snippets.loading" class="hint">{{ t("snippet.loading") }}</p>
      <p v-else-if="snippets.error" class="hint">{{ snippets.error }}</p>
      <p v-else-if="!snippets.items.length" class="hint">{{ t("snippet.empty") }}</p>
      <p v-else-if="!visible.length" class="hint">{{ t("snippet.emptyFilter") }}</p>
      <div v-else class="list">
        <article
          v-for="item in visible"
          :key="item.id"
          class="card"
          @dblclick="openSnippetEditor(item, t('snippet.edit'))"
          @contextmenu.prevent="openMenu($event, item)"
        >
          <span class="logo">
            <UiIcon :icon="ScrollText" :size="22" />
          </span>
          <div class="meta">
            <strong>{{ item.name }}</strong>
            <p>{{ snippetSubtitle(item) }}</p>
          </div>
          <button
            class="edit"
            type="button"
            :title="t('snippet.edit')"
            @click.stop="openSnippetEditor(item, t('snippet.edit'))"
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
.page {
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
.logo {
  width: 36px;
  height: 36px;
  flex-shrink: 0;
  display: grid;
  place-items: center;
  color: var(--accent);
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
