<script setup lang="ts">
import { onMounted } from "vue";
import { useI18n } from "vue-i18n";
import { Window } from "@wailsio/runtime";
import UiButton from "@/components/UiButton.vue";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const win = useWindowStore();
const { t } = useI18n();

onMounted(async () => {
  await Promise.all([settings.load(), win.bootstrapPanel()]);
});

function close() {
  void Window.Close();
}
</script>

<template>
  <!-- 关于窗口：应用名、简介、版本 -->
  <div class="panel-shell">
    <div class="about">
      <strong>{{ t("app.name") }}</strong>
      <p>{{ t("about.desc") }}</p>
      <p class="ver">{{ t("about.version", { version: "0.1.0" }) }}</p>
    </div>
    <div class="footer">
      <UiButton variant="primary" @click="close">{{ t("dialog.ok") }}</UiButton>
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
.about {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 24px 28px;
  text-align: center;
}
.about strong {
  font-size: 22px;
}
.about p {
  margin: 0;
  color: var(--text-muted);
}
.ver {
  font-size: 12px;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  padding: 12px 20px;
  border-top: 1px solid var(--border);
  background: var(--bg);
}
</style>
