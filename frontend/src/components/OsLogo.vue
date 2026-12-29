<script setup lang="ts">
import { computed } from "vue";
import { Server } from "@lucide/vue";
import UiIcon from "@/components/UiIcon.vue";
import { osLogoMap } from "@/assets/os";

/** 主机卡片上的系统标识：未探测时用通用服务器图标，探测后换成对应系统真实 logo。 */
const props = defineProps({
  osId: { type: String, default: "" },
});

const key = computed(() => String(props.osId || "").toLowerCase());
const src = computed(() => osLogoMap[key.value] || "");
</script>

<template>
  <span class="os-logo" :class="{ known: Boolean(src) }">
    <img v-if="src" :src="src" :alt="key" />
    <UiIcon v-else :icon="Server" :size="18" />
  </span>
</template>

<style scoped>
.os-logo {
  width: 40px;
  height: 40px;
  border-radius: 8px;
  background: #eef2f6;
  color: #64748b;
  display: grid;
  place-items: center;
  flex-shrink: 0;
  overflow: hidden;
}
.os-logo.known {
  background: #fff;
  border: 1px solid #e6ebf0;
}
.os-logo img {
  width: 26px;
  height: 26px;
  object-fit: contain;
  display: block;
}
</style>
