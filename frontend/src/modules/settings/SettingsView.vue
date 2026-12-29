<script setup lang="ts">
import { onMounted, reactive, watch } from "vue";
import { useI18n } from "vue-i18n";
import { Window } from "@wailsio/runtime";
import UiButton from "@/components/UiButton.vue";
import UiInput from "@/components/UiInput.vue";
import UiSelect from "@/components/UiSelect.vue";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const win = useWindowStore();
const { t } = useI18n();
const form = reactive({ ...settings.values });
const original = { ...settings.values };
const section = reactive({ current: "appearance" });

onMounted(async () => {
  await Promise.all([settings.load(), win.bootstrapPanel()]);
  Object.assign(form, settings.values);
  Object.assign(original, settings.values);
});

watch(
  () => [form.language, form.terminal_font_size, form.terminal_font],
  () => {
    const size = Number(form.terminal_font_size);
    settings.preview({
      theme: "light",
      language: form.language,
      terminal_font_size:
        Number.isFinite(size) && size >= 10 && size <= 28 ? Math.round(size) : settings.values.terminal_font_size,
      terminal_font: form.terminal_font,
    });
  },
);

function cancel() {
  Object.assign(form, original);
  settings.preview(original);
  void Window.Close();
}

async function save() {
  await settings.save({
    ...form,
    terminal_font_size: settings.clampFontSize(Number(form.terminal_font_size)),
  });
  void Window.Close();
}
</script>

<template>
  <div class="panel-shell">
    <div class="settings">
      <aside>
        <button type="button" :class="{ active: section.current === 'terminal' }" @click="section.current = 'terminal'">
          {{ t("settings.terminal") }}
        </button>
        <button type="button" :class="{ active: section.current === 'appearance' }" @click="section.current = 'appearance'">
          {{ t("settings.appearance") }}
        </button>
      </aside>
      <div class="panel">
        <template v-if="section.current === 'terminal'">
          <label>{{ t("settings.fontSize") }}<UiInput v-model="form.terminal_font_size" type="number" /></label>
          <label>{{ t("settings.fontFamily") }}<UiInput v-model="form.terminal_font" /></label>
        </template>
        <template v-else>
          <label>
            {{ t("settings.language") }}
            <UiSelect
              v-model="form.language"
              :options="[
                { value: 'auto', label: t('settings.languageAuto') },
                { value: 'zh-CN', label: t('settings.languageZh') },
                { value: 'en', label: t('settings.languageEn') },
              ]"
            />
          </label>
          <label class="row"><input v-model="form.confirm_close" type="checkbox" /> {{ t("settings.confirmClose") }}</label>
        </template>
      </div>
    </div>
    <div class="footer">
      <UiButton @click="cancel">{{ t("dialog.cancel") }}</UiButton>
      <UiButton variant="primary" @click="save">{{ t("dialog.ok") }}</UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.panel-shell {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: var(--bg);
}
.settings {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: 180px 1fr;
}
aside {
  border-right: 1px solid var(--border);
  padding: 12px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}
aside button {
  border: 0;
  background: transparent;
  text-align: left;
  padding: 8px 10px;
  border-radius: $radius-sm;
}
aside button:hover {
  background: var(--bg-hover);
}
aside button:active {
  background: var(--bg-press);
}
aside button.active {
  background: var(--bg-active);
}
.panel {
  padding: 16px;
  display: grid;
  gap: 12px;
  align-content: start;
  overflow: auto;
}
label {
  display: grid;
  gap: 6px;
}
.row {
  display: flex;
  align-items: center;
  gap: 8px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 12px 20px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
</style>
