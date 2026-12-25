<script setup lang="ts">
defineProps<{ label: string; active: boolean; disabled: boolean }>();
defineEmits<{ toggle: [] }>();
</script>

<template>
  <button class="switch" role="switch" :aria-checked="active" :aria-label="label" :disabled="disabled" @click="$emit('toggle')">
    <span class="cell"><span class="core" /></span>
  </button>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.switch {
  flex: none;
  border-radius: 8px;
}

.cell {
  position: relative;
  display: grid;
  place-items: center;
  width: 56px;
  height: 48px;
  clip-path: $hexagon;
  background: $muted;
  transition: background 160ms;

  &::before {
    position: absolute;
    inset: 3px;
    clip-path: $hexagon;
    background: $ground;
    content: "";
  }
}

.core {
  position: relative;
  width: 42px;
  height: 36px;
  clip-path: $hexagon;
  background: $active;
  transform: scale(0);
  transition: transform 200ms cubic-bezier(0.2, 1.4, 0.4, 1);
}

.switch:hover:enabled .cell {
  background: $text;
}

.switch:disabled .cell {
  background: $line;
}

.switch[aria-checked="true"] {
  .cell {
    background: $active;
  }

  .core {
    transform: scale(1);
  }
}
</style>
