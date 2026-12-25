<script setup lang="ts">
import { computed } from "vue";
import CheatList from "./components/CheatList.vue";
import GameHeader from "./components/GameHeader.vue";
import GameLibrary from "./components/GameLibrary.vue";
import { useTrainer } from "./useTrainer";

const trainer = useTrainer();
const { games, loaded, problem, selected, selectedKey, session } = trainer;

const selectedSession = computed(() =>
  selected.value && session.value?.executable === selected.value.executable ? session.value : null,
);
</script>

<template>
  <div class="shell">
    <GameLibrary v-model="selectedKey" :games="games" :running="session?.executable ?? ''" />
    <main v-if="selected" :key="selected.key" class="game">
      <GameHeader :game="selected" :session="selectedSession" @launch="trainer.launch(selected)" />
      <CheatList
        :game="selected"
        :session="selectedSession"
        @activate="(cheat, active) => trainer.setActive(cheat, active)"
        @value="(cheat, value) => selected && trainer.setValue(selected, cheat, value)"
        @hotkey="(cheat, hotkey) => selected && trainer.setHotkey(selected, cheat, hotkey)"
      />
    </main>
    <main v-else-if="loaded" class="empty">
      <h1>No games found</h1>
      <p>Install a singleplayer game through Steam, then restart Hexolium.</p>
    </main>
    <p v-if="problem" class="problem" role="alert">{{ problem }}</p>
  </div>
</template>

<style scoped lang="scss">
@use "./styles/tokens" as *;

.shell {
  display: grid;
  grid-template-columns: $sidebar-width minmax(0, 1fr);
  height: 100vh;
}

.game {
  overflow-y: auto;
}

.empty {
  align-self: center;
  padding: $gutter;

  p {
    margin-top: 8px;
    color: $muted;
  }
}

.problem {
  position: fixed;
  right: 24px;
  bottom: 24px;
  max-width: 440px;
  padding: 12px 16px;
  border-radius: 6px;
  background: $warning;
  color: $ground;
  font-weight: 600;

  &::first-letter {
    text-transform: uppercase;
  }
}
</style>
