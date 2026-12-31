<script setup lang="ts">
defineProps({
  modelValue: { type: [String, Number], default: "" },
  options: { type: Array, default: () => [] },
});
const emit = defineEmits(["update:modelValue"]);
</script>

<template>
  <!-- 分段选择：一组互斥选项，选中项浅底加边框 -->
  <div class="ui-seg">
    <button
      v-for="item in options as any[]"
      :key="String(item.value)"
      type="button"
      :class="{ active: String(item.value) === String(modelValue) }"
      @click="emit('update:modelValue', item.value)"
    >
      {{ item.label }}
    </button>
  </div>
</template>

<style scoped lang="scss">
.ui-seg {
  --wails-draggable: no-drag;
  display: inline-flex;
  padding: 2px;
  gap: 2px;
  background: var(--bg-muted);
  border-radius: 10px;
}
.ui-seg button {
  border: 0;
  background: transparent;
  color: var(--text-muted);
  min-height: 28px;
  padding: 0 10px;
  border-radius: 8px;
  white-space: nowrap;
}
.ui-seg button:hover {
  color: var(--text);
}
.ui-seg button.active {
  background: var(--bg-elevated);
  color: var(--text);
  box-shadow: 0 0 0 1px var(--border);
}
</style>
