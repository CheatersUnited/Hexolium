<script setup lang="ts">
import { computed, ref } from "vue";
import CheatList from "./components/CheatList.vue";
import CreatorPicker from "./components/CreatorPicker.vue";
import GameHeader from "./components/GameHeader.vue";
import GameLibrary from "./components/GameLibrary.vue";
import SettingsPanel from "./components/SettingsPanel.vue";
import SmokeLayer from "./components/SmokeLayer.vue";
import WorkshopPage from "./components/WorkshopPage.vue";
import type { Page } from "./page";
import { useAccount } from "./useAccount";
import { useResting } from "./useResting";
import { isSameGame, Phase, useTrainer, type Game } from "./useTrainer";
import { useWorkshop } from "./useWorkshop";

const trainer = useTrainer();
const { games, loaded, preferences, problem, selected, selectedKey, session } = trainer;

const resting = useResting();
const page = ref<Page>("game");
const workshop = useWorkshop(trainer.attempt);
const account = useAccount(trainer.attempt);

function createCheats(game: Game) {
  page.value = "workshop";
  workshop.open(game.name, game.appId, game.executable);
}

const activity = computed(() => {
  if (session.value?.phase !== Phase.Connected) {
    return 0.5;
  }

  return session.value.cheats.some((cheat) => cheat.active) ? 1.15 : 0.8;
});

const energy = computed(() => (activity.value * (preferences.value?.smokeIntensity ?? 0)) / 100);

const selectedSession = computed(() =>
  selected.value && session.value && isSameGame(session.value.executable, selected.value.executable) ? session.value : null,
);
</script>

<template>
  <div class="shell" :class="{ resting, steady: !preferences?.movingLight }">
    <SmokeLayer v-if="preferences?.smoke" :energy="energy" :resting="resting" />
    <GameLibrary
      v-model="selectedKey"
      v-model:page="page"
      :games="games"
      :running="session?.executable ?? ''"
      @favorite="trainer.setFavoriteGame"
    />
    <main v-if="page === 'settings' && preferences" class="game">
      <SettingsPanel
        :preferences="preferences"
        @preview="trainer.previewPreferences"
        @save="trainer.savePreferences"
      />
    </main>
    <main v-else-if="page === 'workshop'" class="game">
      <WorkshopPage :workshop="workshop" :account="account" @launch="(appId) => trainer.launchApp(appId)" />
    </main>
    <main v-else-if="selected" :key="selected.key" class="game">
      <GameHeader :game="selected" :session="selectedSession" @launch="trainer.launch(selected)" />
      <CreatorPicker
        v-if="selected.packs.length > 0"
        :game="selected"
        @select="(pack) => selected && trainer.selectPack(selected, pack)"
        @favorite="trainer.setFavoriteCreator"
        @donate="trainer.openDonation"
      />
      <CheatList
        :game="selected"
        :session="selectedSession"
        @activate="(cheat, active) => trainer.setActive(cheat, active)"
        @value="(cheat, value) => selected && trainer.setValue(selected, cheat, value)"
        @settings="page = 'settings'"
        @create="selected && createCheats(selected)"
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
  @include carbon-weave;

  display: grid;
  grid-template-columns: $sidebar-width minmax(0, 1fr);
  height: 100vh;
  background-color: $ground;
}

.game {
  position: relative;
  overflow-y: auto;
}

.empty {
  position: relative;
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
  padding: 12px 18px;
  border-left: 3px solid $warning;
  background: $carbon-light;
  box-shadow: 0 12px 40px #000;
  font-weight: 600;

  &::first-letter {
    text-transform: uppercase;
  }
}
</style>
