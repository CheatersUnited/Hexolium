<script setup lang="ts">
import { computed } from "vue";
import { Phase, type Game, type Session } from "../useTrainer";

const props = defineProps<{ game: Game; session: Session | null }>();
defineEmits<{ launch: [] }>();

const status = computed(() => {
  switch (props.session?.phase) {
    case Phase.Connecting:
      return "Connecting to the game";
    case Phase.Connected:
      return props.session.verified
        ? "Connected"
        : "Connected. These cheats were not tested with your game version, so some may not work.";
    case Phase.Failed:
      return `Could not connect: ${props.session.problem}`;
    default:
      return props.game.cheats.length > 0 ? "Start the game to use its cheats." : "";
  }
});
</script>

<template>
  <header class="header">
    <img v-if="game.artwork.includes('hero')" class="hero" :src="`/artwork/${game.appId}/hero`" alt="" />
    <div class="content">
      <h1>{{ game.name }}</h1>
      <div class="state">
        <button v-if="!session && game.installed && game.cheats.length > 0" class="play" @click="$emit('launch')">Play</button>
        <p :class="{ connected: session?.phase === Phase.Connected, failed: session?.phase === Phase.Failed }">{{ status }}</p>
      </div>
    </div>
  </header>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.header {
  position: relative;
  display: flex;
  align-items: flex-end;
  min-height: 264px;
  background: $raised;

  &::after {
    position: absolute;
    inset: 0;
    background: linear-gradient(to top, $ground, rgba($ground, 0.72) 38%, transparent 80%);
    content: "";
  }
}

.hero {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  object-fit: cover;
  object-position: center 25%;
}

.content {
  position: relative;
  z-index: 1;
  width: 100%;
  padding: 0 $gutter 20px;
}

h1 {
  font-size: 38px;
  font-stretch: 122%;
  font-weight: 750;
  letter-spacing: -0.01em;
  line-height: 1.05;
  text-wrap: balance;
}

.state {
  display: flex;
  align-items: center;
  gap: 16px;
  min-height: 40px;
  margin-top: 12px;
}

.play {
  padding: 9px 26px;
  border-radius: 6px;
  background: $text;
  color: $ground;
  font-weight: 700;

  &:hover {
    background: #fff;
  }
}

.connected {
  color: $active;
  font-weight: 600;
}

.failed {
  color: $warning;
}
</style>
