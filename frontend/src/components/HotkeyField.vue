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
  min-width: 112px;
  padding: 9px 14px;
  border: 1px solid $line;
  border-radius: 4px;
  background: rgba(#000, 0.3);
  color: $muted;

  &:hover {
    border-color: $muted;
    color: $text;
  }

  &.assigned {
    border-color: #46545a;
    background: linear-gradient(#273136, #12181a);
    box-shadow:
      inset 0 1px 0 rgba(#fff, 0.12),
      0 3px 0 #000;
    color: $text;
    font-weight: 700;
  }

  &.recording {
    @include ring($neon-orbit);

    border-color: transparent;
    background: rgba(#000, 0.6);
    box-shadow: none;
    color: $text;

    &::before {
      animation: orbit 1.6s linear infinite;
    }
  }
}
</style>
