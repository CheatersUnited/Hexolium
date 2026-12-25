<script setup lang="ts">
defineProps<{ label: string; active: boolean }>();
defineEmits<{ toggle: [] }>();
</script>

<template>
  <button class="star" :class="{ active }" :aria-label="label" :aria-pressed="active" :title="label" @click="$emit('toggle')">
    <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
      <defs>
        <linearGradient id="star-neon" x1="0" y1="0" x2="1" y2="0.3">
          <stop offset="0" stop-color="#a4f600" />
          <stop offset="0.5" stop-color="#0df58a" />
          <stop offset="1" stop-color="#00e8ff" />
        </linearGradient>
      </defs>
      <path d="m12 3 2.7 5.8 6.3.8-4.6 4.4 1.2 6.3L12 17.2l-5.6 3.1L7.6 14 3 9.6l6.3-.8z" />
    </svg>
  </button>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.star {
  display: grid;
  flex: none;
  place-items: center;
  width: 34px;
  height: 34px;
  border-radius: 4px;
  color: $muted;

  &:hover {
    color: $text;
  }
}

svg {
  fill: none;
  stroke: currentcolor;
  stroke-linejoin: round;
  stroke-width: 1.7;
}

.active svg {
  fill: url("#star-neon");
  stroke: url("#star-neon");
  filter: drop-shadow(0 0 6px rgba($green, 0.6));
}
</style>
