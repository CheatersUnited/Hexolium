<script setup lang="ts">
import { ref } from "vue";
import { hotkeyFromEvent } from "../hotkeys";

defineProps<{ label: string; hotkey: string }>();
const emit = defineEmits<{ change: [hotkey: string] }>();
const recording = ref(false);

function record(event: KeyboardEvent) {
  if (!recording.value) {
    return;
  }

  event.preventDefault();
  if (event.key === "Escape") {
    recording.value = false;
    return;
  }

  const hotkey = event.key === "Backspace" ? "" : hotkeyFromEvent(event);
  if (hotkey !== null) {
    recording.value = false;
    emit("change", hotkey);
  }
}
</script>

<template>
  <button
    class="hotkey"
    :class="{ recording, assigned: hotkey !== '' }"
    :aria-label="`Hotkey for ${label}: ${hotkey || 'none'}`"
    title="Use a function key or a combination with Ctrl, Alt or Shift. Backspace removes the hotkey."
    @click="recording = true"
    @blur="recording = false"
    @keydown="record"
  >
    {{ recording ? "Press a key" : hotkey || "Set hotkey" }}
  </button>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.hotkey {
  min-width: 108px;
  padding: 6px 12px 8px;
  border: 1px solid $line;
  border-radius: 6px;
  color: $muted;

  &:hover {
    border-color: $muted;
  }

  &.assigned {
    border-color: $muted;
    box-shadow: inset 0 -3px 0 $line;
    color: $text;
    font-weight: 600;
  }

  &.recording {
    border-color: $focus;
    color: $focus;
  }
}
</style>
