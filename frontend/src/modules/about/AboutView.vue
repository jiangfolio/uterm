<script setup lang="ts">
import { onMounted, onUnmounted } from "vue";
import { useI18n } from "vue-i18n";
import { Browser } from "@wailsio/runtime";
import UiButton from "@/components/UiButton.vue";
import sponsorQr from "@/assets/sponsor-wechat.png";
import appIcon from "@/assets/uterm-icon.svg";
import { hidePanelWindow, onPanelShow, revealCurrentWindow } from "@/services/panel";
import { useSettingsStore } from "@/stores/settings";
import { useWindowStore } from "@/stores/window";

const settings = useSettingsStore();
const win = useWindowStore();
const { t } = useI18n();
const panelWindow = new URLSearchParams(window.location.search).get("panel") === "about";
let offShow: (() => void) | null = null;

onMounted(async () => {
  if (panelWindow) {
    await Promise.all([settings.load(), win.bootstrapPanel()]);
    await revealCurrentWindow();
    offShow = onPanelShow((name) => {
      if (!name || name === "about") {
        void settings.load();
      }
    });
    return;
  }
  await settings.load();
});

onUnmounted(() => {
  offShow?.();
});

const repoLinks = [
  { label: "Gitee", url: "https://gitee.com/jiangfolio/uterm" },
  { label: "GitHub", url: "https://github.com/jiangfolio/uterm" },
];

/** 用系统浏览器打开仓库地址。 */
function openRepo(url: string) {
  void Browser.OpenURL(url);
}

/** 独立关于窗口点确定后隐藏；主窗口页关掉关于标签。 */
async function close() {
  if (panelWindow) {
    void hidePanelWindow();
    return;
  }
  const tab = win.tabs.find((item) => item.kind === "about");
  if (tab) {
    await win.closeTab(tab.id);
  }
}
</script>

<template>
  <!-- 关于窗口：应用信息，以及赞助喝杯咖啡的收款码 -->
  <div class="panel-shell">
    <div class="about">
      <button type="button" class="logo-btn" :title="repoLinks[1].url" @click="openRepo(repoLinks[1].url)">
        <img class="logo" :src="appIcon" :alt="t('app.name')" />
      </button>
      <strong>{{ t("app.name") }}</strong>
      <p>{{ t("about.desc") }}</p>
      <p class="ver">{{ t("about.version", { version: "0.1.1" }) }}</p>
      <p class="repos">
        <button v-for="item in repoLinks" :key="item.url" type="button" class="link" @click="openRepo(item.url)">
          {{ item.label }}
        </button>
      </p>
      <section class="sponsor">
        <h2>{{ t("about.sponsor") }}</h2>
        <p>{{ t("about.sponsorHint") }}</p>
        <img :src="sponsorQr" :alt="t('about.sponsor')" />
      </section>
    </div>
    <div v-if="panelWindow" class="footer">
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
  gap: 8px;
  padding: 20px 24px 12px;
  text-align: center;
  overflow: auto;
}
.logo-btn {
  padding: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}
.logo {
  width: 72px;
  height: 72px;
  border-radius: 16px;
  box-shadow: 0 0 0 1px var(--border);
}
.repos {
  display: flex;
  gap: 12px;
}
.link {
  border: 0;
  background: transparent;
  color: var(--accent);
  cursor: pointer;
  padding: 0;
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
.sponsor {
  width: 100%;
  margin-top: 8px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}
.sponsor h2 {
  margin: 0;
  font-size: 16px;
}
.sponsor img {
  width: min(160px, 100%);
  height: auto;
  border-radius: $radius-sm;
}
.footer {
  flex-shrink: 0;
  display: flex;
  justify-content: flex-end;
  padding: 12px 20px;
  border-top: 0;
  background: var(--bg);
}
</style>
