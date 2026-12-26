<script setup lang="ts">
import { computed, ref } from "vue";
import CheatList from "./components/CheatList.vue";
import CreatorPicker from "./components/CreatorPicker.vue";
import GameHeader from "./components/GameHeader.vue";
import GameLibrary from "./components/GameLibrary.vue";
import SettingsPanel from "./components/SettingsPanel.vue";
import SmokeLayer from "./components/SmokeLayer.vue";
import UpdateNotice from "./components/UpdateNotice.vue";
import WorkshopPage from "./components/WorkshopPage.vue";
import type { Page } from "./page";
import { useAccount } from "./useAccount";
import { useLaunch } from "./useLaunch";
import { useResting } from "./useResting";
import { isSameGame, Phase, useTrainer, type Game } from "./useTrainer";
import { useUpdate } from "./useUpdate";
import { useWorkshop } from "./useWorkshop";

const trainer = useTrainer();
const { games, loaded, preferences, problem, selected, selectedKey, session } = trainer;

const resting = useResting();
const page = ref<Page>("game");
const workshop = useWorkshop(trainer.attempt);
const account = useAccount(trainer.attempt);
const { state: update, progress: updateProgress, check: checkUpdate, install: installUpdate } = useUpdate(trainer.attempt);

const launch = useLaunch(trainer.attempt, (appId) => {
  if (workshop.isOpen && workshop.state?.game.appId === appId) {
    return workshop.state.phase;
  }

  const running = session.value?.executable ?? "";
  return games.value.some((game) => game.appId === appId && isSameGame(game.executable, running)) ? session.value?.phase : undefined;
});

function createCheats(game: Game) {
  page.value = "workshop";
  workshop.open(game.name, game.appId, game.otherVersion ? "" : game.executable);
}

async function allowAccess() {
  await trainer.allowAccess();
  await workshop.retry();
}

const activity = computed(() => {
  if (launch.running.value) {
    return 1.15;
  }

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
    >
      <template #notice>
        <UpdateNotice v-if="update?.available" :state="update" :progress="updateProgress" @install="installUpdate" />
      </template>
    </GameLibrary>
    <main v-if="page === 'settings' && preferences" class="game">
      <SettingsPanel
        :preferences="preferences"
        :update="update"
        :attempt="trainer.attempt"
        @check="checkUpdate"
        @preview="trainer.previewPreferences"
        @save="trainer.savePreferences"
      />
    </main>
    <main v-else-if="page === 'workshop'" class="game">
      <WorkshopPage :workshop="workshop" :account="account" :launch="launch.of" @launch="launch.start" @cancel="launch.stop" @allow="allowAccess" />
    </main>
    <main v-else-if="selected" :key="selected.key" class="game">
      <GameHeader :game="selected" :session="selectedSession" :launch="launch.of(selected.appId)" @launch="launch.start(selected.appId)" @cancel="launch.stop" @allow="allowAccess" />
      <CreatorPicker
        v-if="selected.packs.length > 0"
        :game="selected"
        @select="(packIds) => selected && trainer.selectPacks(selected, packIds)"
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
    <div v-if="problem" class="problem" role="alert"><p>{{ problem }}</p></div>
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

  p {
    @include warning;

    color: $text;
    overflow-wrap: anywhere;

    &::before {
      background: $warning;
    }

    &::first-letter {
      text-transform: uppercase;
    }
  }
}
</style>
