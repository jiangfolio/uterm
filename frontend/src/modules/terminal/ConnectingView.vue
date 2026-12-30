<script setup lang="ts">
import { computed } from "vue";
import { useI18n } from "vue-i18n";
import OsLogo from "@/components/OsLogo.vue";
import UiButton from "@/components/UiButton.vue";
import { retryConnecting } from "@/services/connect";
import { translateError } from "@/services/errors";
import { useWindowStore } from "@/stores/window";

const props = defineProps({
  tab: { type: Object, required: true },
});

const win = useWindowStore();
const { t } = useI18n();

const failed = computed(() => Boolean(props.tab?.connect_error) && !props.tab?.connecting);
const failText = computed(() => translateError(props.tab?.connect_error || "", t("hosts.connectFailed")));
const target = computed(() => {
  if (!props.tab?.host_id) {
    return t("nav.local");
  }
  const user = props.tab.connect_username || "";
  const address = props.tab.connect_address || "";
  const port = Number(props.tab.connect_port) || 22;
  if (!address) {
    return user;
  }
  return `${user ? `${user}@` : ""}${address}:${port}`;
});

async function cancel() {
  await win.closeTab(props.tab.id, false);
}

async function retry() {
  await retryConnecting(props.tab);
}
</script>

<template>
  <!-- 进入终端前的中间态：直接铺在页面上，失败后可重试或关闭 -->
  <div class="connecting">
    <OsLogo :os-id="tab.connect_os_id || ''" />
    <strong>{{ tab.title }}</strong>
    <p class="target">{{ target }}</p>
    <div class="track" :class="{ failed, busy: tab.connecting }">
      <span class="bar" />
    </div>
    <p class="status">{{ failed ? failText : t("terminal.connecting") }}</p>
    <div class="actions">
      <UiButton v-if="failed" variant="primary" @click="retry">{{ t("terminal.retry") }}</UiButton>
      <UiButton @click="cancel">{{ failed ? t("dialog.cancel") : t("terminal.cancelConnect") }}</UiButton>
    </div>
  </div>
</template>

<style scoped lang="scss">
.connecting {
  height: 100%;
  display: grid;
  justify-items: center;
  align-content: center;
  gap: 8px;
  background: var(--bg-muted);
}
.connecting strong {
  margin-top: 6px;
  font-size: 16px;
}
.target,
.status {
  margin: 0;
  color: var(--text-muted);
  font-size: 12px;
  text-align: center;
}
.track {
  width: min(220px, calc(100% - 64px));
  height: 4px;
  margin: 10px 0 2px;
  overflow: hidden;
  border-radius: 999px;
  background: var(--bg-muted);
}
.bar {
  display: block;
  width: 36%;
  height: 100%;
  border-radius: inherit;
  background: var(--accent);
}
.track.busy .bar {
  animation: slide 1.1s ease-in-out infinite;
}
.track.failed .bar {
  width: 100%;
  background: var(--danger);
  animation: none;
}
.actions {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
@keyframes slide {
  0% {
    transform: translateX(-120%);
  }
  100% {
    transform: translateX(280%);
  }
}
</style>
