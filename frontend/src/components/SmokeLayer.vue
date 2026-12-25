<script setup lang="ts">
import { onMounted, onUnmounted, ref, watch } from "vue";
import { createSmoke, type Smoke } from "../smoke";
import { burstEvent } from "../burst";

const props = defineProps<{ energy: number; resting: boolean }>();
const canvas = ref<HTMLCanvasElement | null>(null);
let smoke: Smoke | null = null;

function burst(event: Event) {
  const { x, y } = (event as CustomEvent<{ x: number; y: number }>).detail;
  smoke?.burst(x, y);
}

onMounted(() => {
  smoke = createSmoke(canvas.value!);
  smoke?.setEnergy(props.energy);
  smoke?.setResting(props.resting);
  window.addEventListener(burstEvent, burst);
});
onUnmounted(() => {
  window.removeEventListener(burstEvent, burst);
  smoke?.dispose();
});
watch(
  () => props.energy,
  (energy) => smoke?.setEnergy(energy),
);
watch(
  () => props.resting,
  (resting) => smoke?.setResting(resting),
);
</script>

<template>
  <canvas ref="canvas" class="smoke" aria-hidden="true" />
</template>

<style scoped lang="scss">
.smoke {
  position: fixed;
  inset: 0;
  width: 100%;
  height: 100%;
  pointer-events: none;
}
</style>
