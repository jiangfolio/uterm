<script setup lang="ts">
import { ref } from "vue";
import { Eye, EyeOff } from "@lucide/vue";
import { useI18n } from "vue-i18n";
import UiIcon from "@/components/UiIcon.vue";

defineProps({
  modelValue: { type: String, default: "" },
});
const emit = defineEmits(["update:modelValue"]);
const { t } = useI18n();
const visible = ref(false);

/** 切换密码明文与密文显示。 */
function toggleVisible() {
  visible.value = !visible.value;
}
</script>

<template>
  <div class="password-field">
    <input
      class="ui-input"
      :type="visible ? 'text' : 'password'"
      :value="modelValue"
      autocomplete="off"
      @input="emit('update:modelValue', ($event.target as HTMLInputElement).value)"
    />
    <button
      class="toggle"
      type="button"
      :title="visible ? t('hostEditor.hideSecret') : t('hostEditor.showSecret')"
      @click="toggleVisible"
    >
      <UiIcon :icon="visible ? EyeOff : Eye" :size="16" />
    </button>
  </div>
</template>

<style scoped lang="scss">
.password-field {
  position: relative;
  width: 100%;
}
.ui-input {
  width: 100%;
  border: 1px solid var(--border);
  background: var(--bg-elevated);
  border-radius: $radius-sm;
  padding: 8px 36px 8px 10px;
  outline: none;
}
.ui-input:hover {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
}
.ui-input:focus {
  border-color: var(--accent);
  box-shadow: var(--focus);
}
.toggle {
  position: absolute;
  top: 50%;
  right: 6px;
  width: 28px;
  height: 28px;
  margin-top: -14px;
  border: 0;
  border-radius: $radius-sm;
  background: transparent;
  color: var(--text-muted);
  display: grid;
  place-items: center;
}
.toggle:hover {
  background: var(--bg-hover);
  color: var(--text);
}
</style>
