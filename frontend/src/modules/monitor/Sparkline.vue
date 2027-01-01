<script setup lang="ts">
import { computed } from "vue";

const props = defineProps({
  values: { type: Array, default: () => [] },
  color: { type: String, default: "#3b6fd8" },
});

const points = computed(() => {
  const list = (Array.isArray(props.values) ? props.values : []).map((item) => Number(item || 0));
  if (list.length === 0) {
    return { line: "", area: "" };
  }
  const max = Math.max(...list);
  const min = Math.min(...list);
  const flat = max === min;
  const span = flat ? 1 : max - min;
  const coords = list.map((value, idx) => {
    const x = list.length === 1 ? 0 : (idx / (list.length - 1)) * 100;
    const y = flat ? 14 : 26 - ((value - min) / span) * 22;
    return `${x.toFixed(2)},${y.toFixed(2)}`;
  });
  return {
    line: coords.join(" "),
    area: `0,28 ${coords.join(" ")} 100,28`,
  };
});
</script>

<template>
  <!-- 资源变化幅度：无坐标轴的迷你折线 -->
  <svg class="spark" viewBox="0 0 100 28" preserveAspectRatio="none" aria-hidden="true">
    <polygon v-if="points.area" :points="points.area" :fill="color" opacity="0.12" />
    <polyline v-if="points.line" :points="points.line" fill="none" :stroke="color" stroke-width="1.6" stroke-linejoin="round" stroke-linecap="round" />
  </svg>
</template>

<style scoped>
.spark {
  width: 100%;
  height: 28px;
  display: block;
}
</style>
