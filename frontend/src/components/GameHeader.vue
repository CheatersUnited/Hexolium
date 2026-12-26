<script setup lang="ts">
import { computed } from "vue";
import { overdueText, type Launch } from "../useLaunch";
import { Phase, type Game, type Session } from "../useTrainer";
import AccessRequest from "./AccessRequest.vue";
import LaunchProgress from "./LaunchProgress.vue";

const props = defineProps<{ game: Game; session: Session | null; launch: Launch }>();
defineEmits<{ launch: []; cancel: []; allow: [] }>();

const forLinux = computed(() => !props.game.executable.toLowerCase().endsWith(".exe"));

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
      if (props.launch.overdue) {
        return overdueText;
      }

      if (props.game.otherVersion) {
        return forLinux.value
          ? "These cheats are for the Linux version of the game, but the Windows version is installed."
          : "These cheats are for the Windows version of the game, but another version is installed. You can force the use of Proton in the properties of the game in Steam.";
      }

      return props.game.cheats.length > 0 ? "Start the game to use its cheats." : "";
  }
});

const warned = computed(() => {
  switch (props.session?.phase) {
    case Phase.Failed:
      return true;
    case Phase.Connected:
      return !props.session.verified;
    default:
      return !props.session && (props.launch.overdue || props.game.otherVersion);
  }
});
</script>

<template>
  <header class="header">
    <div v-if="game.artwork.includes('hero')" class="hero">
      <img :src="`/artwork/${game.appId}/hero`" alt="" />
    </div>
    <div class="content">
      <h1>{{ game.name }}</h1>
      <LaunchProgress v-if="launch.stage" class="state" :stage="launch.stage" @cancel="$emit('cancel')" />
      <AccessRequest v-else-if="session?.protected" class="state" @allow="$emit('allow')" />
      <div v-else class="state">
        <button v-if="!session && game.installed && game.appId > 0 && game.cheats.length > 0" class="play" @click="$emit('launch')">Play</button>
        <p :class="{ connected: session?.phase === Phase.Connected && !warned, warned }">{{ status }}</p>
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
  min-height: 330px;
}

.hero {
  position: absolute;
  inset: 0;
  isolation: isolate;
  mask: linear-gradient(#000, rgba(#000, 0.82) 35%, rgba(#000, 0.3) 68%, transparent 96%);

  img {
    width: 100%;
    height: 100%;
    object-fit: cover;
    object-position: center 25%;
    filter: contrast(1.1) saturate(0.8) brightness(1.12);
  }

  &::after {
    position: absolute;
    inset: 0;
    background:
      radial-gradient(120% 90% at 50% 0, transparent 30%, rgba(#000, 0.55)),
      linear-gradient(100deg, #6f9a1c, #1f9a68 48%, #1a8fa3);
    mix-blend-mode: multiply;
    opacity: 0.88;
    content: "";
  }
}

.content {
  position: relative;
  width: 100%;
  padding: 0 $gutter 26px;
}

h1 {
  font-size: 46px;
  font-stretch: 125%;
  font-weight: 820;
  letter-spacing: -0.015em;
  line-height: 1;
  text-shadow: 0 2px 30px rgba(#000, 0.8);
  text-wrap: balance;
}

.state {
  display: flex;
  align-items: center;
  gap: 18px;
  min-height: 46px;
  margin-top: 16px;
  text-shadow: 0 1px 12px #000;
}

.play {
  @include chamfer(11px);

  padding: 12px 36px;
  background: $neon;
  background-size: 180% 100%;
  color: #02110b;
  font-size: 16px;
  font-stretch: 115%;
  font-weight: 800;
  transition: background-position 300ms;

  &:hover {
    background-position: 100% 0;
  }
}

.connected {
  background: $neon;
  background-clip: text;
  color: transparent;
  font-weight: 700;
  text-shadow: none;
}

.warned {
  @include warning;
}

@media (max-width: 1000px) {
  .header {
    min-height: 240px;
  }

  h1 {
    font-size: 34px;
  }
}
</style>
