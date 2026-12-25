<script setup lang="ts">
import { nextTick, ref, watch } from "vue";
import type { Value } from "../../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/models";

const props = defineProps<{ label: string; value: Value }>();
const emit = defineEmits<{ change: [value: number] }>();
const text = ref(String(props.value.current));

watch(
  () => props.value,
  (value) => (text.value = String(value.current)),
);

async function commit() {
  const number = Number(text.value);
  if (String(text.value).trim() === "" || !Number.isFinite(number)) {
    await nextTick();
    text.value = String(props.value.current);
    return;
  }

  if (number !== props.value.current) {
    emit("change", number);
  }
}
</script>

<template>
  <input
    v-model="text"
    class="value"
    type="number"
    :aria-label="label"
    :min="value.minimum ?? undefined"
    :max="value.maximum ?? undefined"
    :step="value.decimal ? 'any' : 1"
    @change="commit"
    @keydown.enter="($event.target as HTMLInputElement).blur()"
  />
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.value {
  width: 92px;
  padding: 9px 12px;
  border: 1px solid $line;
  border-radius: 4px;
  background: rgba(#000, 0.5);
  font-variant-numeric: tabular-nums;
  font-weight: 600;
  text-align: right;
  appearance: textfield;

  &:hover {
    border-color: $muted;
  }

  &:focus {
    border-color: $green;
    outline: none;
    box-shadow: 0 0 18px rgba($green, 0.22);
  }

  &::-webkit-inner-spin-button {
    display: none;
  }
}
</style>
