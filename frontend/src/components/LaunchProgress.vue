<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { burstFrom } from "../burst";
import type { Stage } from "../useLaunch";

const props = defineProps<{ stage: Stage }>();
defineEmits<{ cancel: [] }>();
const hexagon = ref<HTMLElement | null>(null);

const text = computed(() => {
  switch (props.stage) {
    case "ready":
      return "Ready";
    case "connecting":
      return "Connecting to the game";
    default:
      return "Starting the game";
  }
});

onMounted(() => burstFrom(hexagon.value!));
watch(
  () => props.stage,
  (stage) => {
    if (stage === "ready") {
      burstFrom(hexagon.value!);
    }
  },
);
</script>

<template>
  <div class="launch" :class="stage">
    <span ref="hexagon" class="hexagon" aria-hidden="true"><span class="core" /></span>
    <p role="status">{{ text }}</p>
    <button v-if="stage === 'starting'" class="quiet" @click="$emit('cancel')">Stop waiting</button>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.launch {
  display: flex;
  align-items: center;
  gap: 16px;
}

.hexagon {
  position: relative;
  display: grid;
  flex: none;
  place-items: center;
  width: 53px;
  height: 46px;
  clip-path: $hexagon;
  background: $neon-orbit;
  animation: orbit 1.5s linear infinite;

  &::before {
    position: absolute;
    inset: 3px;
    clip-path: $hexagon;
    background: #050708;
    content: "";
  }
}

.core {
  position: relative;
  width: 39px;
  height: 34px;
  clip-path: $hexagon;
  background: $neon;
  transform: scale(0.5);
  animation: charge 1.5s ease-in-out infinite;
}

@keyframes charge {
  0%,
  100% {
    transform: scale(0.2) rotate(-60deg);
  }

  60% {
    transform: scale(0.75);
  }
}

.connecting .core {
  animation-duration: 0.75s;
}

.ready {
  .hexagon {
    background: $neon;
    animation: none;
  }

  .core {
    transform: none;
    animation: lock 420ms cubic-bezier(0.2, 1.6, 0.4, 1);
  }
}

@keyframes lock {
  from {
    transform: scale(0.2) rotate(-60deg);
  }
}

p {
  font-size: 16px;
  font-weight: 700;
}
</style>
