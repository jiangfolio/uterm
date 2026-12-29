<script setup lang="ts">
defineProps({
  modelValue: { type: [String, Number], default: "" },
  placeholder: { type: String, default: "" },
  type: { type: String, default: "text" },
});
const emit = defineEmits(["update:modelValue"]);
</script>

<template>
  <input
    class="ui-input"
    :type="type"
    :placeholder="placeholder"
    :value="modelValue"
    @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
  />
</template>

<style scoped lang="scss">
.ui-input {
  width: 100%;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: $radius-sm;
  height: 32px;
  padding: 0 10px;
  outline: none;
  transition:
    border-color 140ms ease,
    box-shadow 140ms ease,
    background-color 140ms ease;
}
.ui-input:hover {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
}
.ui-input:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
</style>
