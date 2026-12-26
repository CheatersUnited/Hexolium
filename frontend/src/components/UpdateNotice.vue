<script setup lang="ts">
import { computed } from "vue";
import { UpdatePhase, type UpdateState } from "../useUpdate";

const props = defineProps<{ state: UpdateState; progress: number }>();
defineEmits<{ install: [] }>();

const waiting = computed(() => props.state.phase === UpdatePhase.Available);

const status = computed(() => {
  switch (props.state.phase) {
    case UpdatePhase.Downloading:
      return `Downloading ${Math.round(props.progress * 100)}%`;
    case UpdatePhase.Restarting:
      return "Restarting";
    default:
      return props.state.manual ? "Get the new package for your system." : "Hexolium restarts to update.";
  }
});
</script>

<template>
  <section class="notice" aria-label="Update">
    <h2>Version {{ state.available }} is available</h2>
    <p role="status">{{ status }}</p>
    <button v-if="waiting" @click="$emit('install')">{{ state.manual ? "Open downloads" : "Update and restart" }}</button>
    <div v-else class="track"><div class="bar" :style="{ transform: `scaleX(${progress})` }" /></div>
  </section>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.notice {
  @include ring(linear-gradient(100deg, $lime, $green 40%, rgba($cyan, 0.3)));

  margin: 0 12px 12px;
  padding: 14px;
  border-radius: 4px;
  background: linear-gradient(100deg, rgba($lime, 0.12), rgba($cyan, 0.05) 80%);
}

h2 {
  font-size: 15px;
  font-stretch: 106%;
  font-weight: 700;
}

p {
  margin-top: 2px;
  color: $muted;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}

button {
  @include primary-button;

  width: 100%;
  margin-top: 12px;
  padding-inline: 12px;
}

.track {
  height: 4px;
  margin-top: 14px;
  background: $line;
}

.bar {
  height: 100%;
  background: $neon;
  transform-origin: left;
  transition: transform 200ms linear;
}
</style>
