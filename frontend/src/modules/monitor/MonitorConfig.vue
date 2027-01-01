<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { X } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiButton from "@/components/UiButton.vue";
import UiIcon from "@/components/UiIcon.vue";
import UiInput from "@/components/UiInput.vue";
import UiSwitch from "@/components/UiSwitch.vue";
import { monitorApi } from "@/services/api";

const props = defineProps({
  hostId: { type: String, default: "" },
  hostName: { type: String, default: "" },
});
const emit = defineEmits(["close", "saved"]);
const { t } = useI18n();
const loading = ref(false);
const saving = ref(false);
const error = ref("");
const processQuery = ref("");
const containerQuery = ref("");
const targets = ref<any>({ processes: [], containers: [] });
const form = reactive({
  telemetry_enabled: true,
  interval_sec: 5,
  retain_hours: 24,
  collect_docker: true,
  collect_process: true,
  process_top: 8,
  process_names: [] as string[],
  container_names: [] as string[],
});

const processChoices = computed(() => filterTargets(targets.value.processes, processQuery.value, form.process_names));
const containerChoices = computed(() => filterTargets(targets.value.containers, containerQuery.value, form.container_names));

/** 合并已选名称和当前可选列表，避免搜索后丢掉勾选。 */
function filterTargets(list: any, query: string, selected: string[]) {
  const seen = new Set<string>();
  const out: any[] = [];
  const text = String(query || "").trim().toLowerCase();
  for (const name of selected || []) {
    const key = String(name || "").toLowerCase();
    if (!key || seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push({ id: name, name });
  }
  for (const item of Array.isArray(list) ? list : []) {
    const name = String(item?.name || "");
    const key = name.toLowerCase();
    if (!key || seen.has(key)) {
      continue;
    }
    if (text && !key.includes(text)) {
      continue;
    }
    seen.add(key);
    out.push({ id: name, name });
  }
  return out;
}

function hasName(list: string[], name: string) {
  return (list || []).some((item) => String(item).toLowerCase() === String(name).toLowerCase());
}

function toggleName(list: string[], name: string) {
  const key = String(name || "");
  if (!key) {
    return list;
  }
  if (hasName(list, key)) {
    return list.filter((item) => String(item).toLowerCase() !== key.toLowerCase());
  }
  return [...list, key];
}

async function load() {
  // 1. 读取该主机已保存配置
  // 2. 拉取当前进程和容器供勾选
  loading.value = true;
  error.value = "";
  try {
    const cfg = ((await monitorApi.GetConfig(props.hostId)) || {}) as any;
    form.telemetry_enabled = cfg.telemetry_enabled !== false;
    form.interval_sec = Number(cfg.interval_sec) || 5;
    form.retain_hours = Number(cfg.retain_hours) || 24;
    form.collect_docker = cfg.collect_docker !== false;
    form.collect_process = cfg.collect_process !== false;
    form.process_top = Number(cfg.process_top) || 8;
    form.process_names = Array.isArray(cfg.process_names) ? cfg.process_names : [];
    form.container_names = Array.isArray(cfg.container_names) ? cfg.container_names : [];
    targets.value = ((await monitorApi.ListCollectTargets(props.hostId)) || { processes: [], containers: [] }) as any;
  } catch (err: any) {
    error.value = err?.message || t("monitor.loadFailed");
  } finally {
    loading.value = false;
  }
}

async function save() {
  // 1. 收敛间隔、保留期和开关
  // 2. 把勾选名单一并提交给该主机
  saving.value = true;
  error.value = "";
  try {
    await monitorApi.SaveConfig(props.hostId, {
      telemetry_enabled: Boolean(form.telemetry_enabled),
      interval_sec: Number(form.interval_sec) || 5,
      retain_hours: Number(form.retain_hours) || 24,
      collect_docker: Boolean(form.collect_docker),
      collect_process: Boolean(form.collect_process),
      process_top: Number(form.process_top) || 8,
      process_names: form.process_names,
      container_names: form.container_names,
    });
    emit("saved");
    emit("close");
  } catch (err: any) {
    error.value = err?.message || t("monitor.saveFailed");
  } finally {
    saving.value = false;
  }
}

onMounted(() => {
  void load();
});
</script>

<template>
  <div class="mask" @click="emit('close')">
    <section class="dialog" @click.stop>
      <header>
        <strong>{{ t("monitor.configTitle", { name: hostName || hostId }) }}</strong>
        <button type="button" class="icon-close" :title="t('tab.close')" @click="emit('close')">
          <UiIcon :icon="X" :size="16" />
        </button>
      </header>
      <div class="body">
        <p v-if="error" class="error">{{ error }}</p>
        <p v-else-if="loading" class="muted">{{ t("hosts.loading") }}</p>
        <div class="grid">
          <label>
            {{ t("monitor.interval") }}
            <UiInput v-model="form.interval_sec" />
          </label>
          <label>
            {{ t("monitor.retainHours") }}
            <UiInput v-model="form.retain_hours" />
          </label>
          <label>
            {{ t("monitor.processTop") }}
            <UiInput v-model="form.process_top" />
          </label>
        </div>
        <div class="switch-row">
          <span>{{ t("monitor.collectDocker") }}</span>
          <UiSwitch v-model="form.collect_docker" />
        </div>
        <div v-if="form.collect_docker" class="picker">
          <UiInput v-model="containerQuery" :placeholder="t('monitor.pickContainers')" />
          <p class="muted">{{ form.container_names.length ? t("monitor.selectedCount", { count: form.container_names.length }) : t("monitor.allContainers") }}</p>
          <div class="choices">
            <label v-for="item in containerChoices" :key="item.id" class="choice">
              <input type="checkbox" :checked="hasName(form.container_names, item.name)" @change="form.container_names = toggleName(form.container_names, item.name)" />
              <i />
              <span>{{ item.name }}</span>
            </label>
          </div>
        </div>
        <div class="switch-row">
          <span>{{ t("monitor.collectProcess") }}</span>
          <UiSwitch v-model="form.collect_process" />
        </div>
        <div v-if="form.collect_process" class="picker">
          <UiInput v-model="processQuery" :placeholder="t('monitor.pickProcesses')" />
          <p class="muted">{{ form.process_names.length ? t("monitor.selectedCount", { count: form.process_names.length }) : t("monitor.topProcesses") }}</p>
          <div class="choices">
            <label v-for="item in processChoices" :key="item.id" class="choice">
              <input type="checkbox" :checked="hasName(form.process_names, item.name)" @change="form.process_names = toggleName(form.process_names, item.name)" />
              <i />
              <span>{{ item.name }}</span>
            </label>
          </div>
        </div>
      </div>
      <footer>
        <UiButton @click="emit('close')">{{ t("dialog.cancel") }}</UiButton>
        <UiButton variant="primary" :disabled="saving || loading" @click="save">{{ saving ? t("sftp.saving") : t("dialog.ok") }}</UiButton>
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
  width: min(520px, calc(100% - 48px));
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
.body {
  min-height: 0;
  overflow: auto;
  display: grid;
  gap: 12px;
}
header,
.switch-row,
footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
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
.grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 8px;
}
.grid label {
  display: grid;
  gap: 6px;
  color: var(--text-muted);
  font-size: 12px;
}
.picker {
  display: grid;
  gap: 6px;
}
.choices {
  max-height: 140px;
  overflow: auto;
  display: grid;
  gap: 4px;
}
.choice {
  position: relative;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 28px;
  font-size: 12px;
  cursor: pointer;
}
.choice input {
  position: absolute;
  opacity: 0;
  pointer-events: none;
}
.choice i {
  width: 16px;
  height: 16px;
  display: grid;
  place-items: center;
  flex: none;
  border: 1.5px solid color-mix(in srgb, var(--text-muted) 45%, var(--border));
  border-radius: 5px;
  background: var(--bg-elevated);
}
.choice input:checked + i {
  border-color: var(--accent);
  background: var(--accent);
}
.choice input:checked + i::after {
  content: "";
  width: 4px;
  height: 8px;
  margin-top: -1px;
  border: solid var(--accent-text);
  border-width: 0 1.5px 1.5px 0;
  transform: rotate(45deg);
}
.choice input:focus-visible + i {
  box-shadow: var(--focus);
}
.muted,
.error {
  margin: 0;
  font-size: 12px;
}
.muted {
  color: var(--text-muted);
}
.error {
  color: var(--danger);
}
footer {
  justify-content: flex-end;
}
</style>
