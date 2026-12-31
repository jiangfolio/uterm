<script setup lang="ts">
defineProps({
  modelValue: { type: Boolean, default: false },
  disabled: { type: Boolean, default: false },
});
const emit = defineEmits(["update:modelValue"]);
</script>

<template>
  <!-- 开关：开为黑色，关为灰色，点击切换布尔值 -->
  <button
    class="ui-switch"
    :class="{ on: modelValue }"
    type="button"
    role="switch"
    :aria-checked="modelValue"
    :disabled="disabled"
    @click="emit('update:modelValue', !modelValue)"
  >
    <span class="knob" />
  </button>
</template>

<style scoped lang="scss">
.ui-switch {
  --wails-draggable: no-drag;
  width: 40px;
  height: 24px;
  padding: 2px;
  border: 0;
  border-radius: 999px;
  background: #d1d1d6;
  display: flex;
  align-items: center;
  flex-shrink: 0;
}
.ui-switch.on {
  background: var(--switch);
  justify-content: flex-end;
}
.knob {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  background: #fff;
  box-shadow: 0 1px 3px rgba(28, 28, 30, 0.18);
}
.ui-switch:disabled {
  opacity: 0.5;
}
</style>
