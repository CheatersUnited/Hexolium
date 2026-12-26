<script setup lang="ts">
import { onMounted, onUnmounted } from "vue";
import type { AccountModel } from "../useAccount";
import type { Launch } from "../useLaunch";
import type { WorkshopModel } from "../useWorkshop";
import AccountPanel from "./AccountPanel.vue";
import GameWorkshop from "./GameWorkshop.vue";

const props = defineProps<{ workshop: WorkshopModel; account: AccountModel; launch: (appId: number) => Launch }>();
defineEmits<{ launch: [appId: number]; cancel: []; allow: [] }>();
const programInterval = 3000;
let timer = 0;

function refresh() {
  if (!props.workshop.isOpen) {
    props.workshop.loadPrograms();
  }
}

onMounted(() => {
  props.workshop.loadDrafts();
  props.account.load();
  refresh();
  timer = window.setInterval(refresh, programInterval);
});
onUnmounted(() => window.clearInterval(timer));
</script>

<template>
  <GameWorkshop v-if="workshop.isOpen" :workshop="workshop" :account="account" :launch="launch(workshop.state?.game.appId ?? 0)" @launch="(appId) => $emit('launch', appId)" @cancel="$emit('cancel')" @allow="$emit('allow')" />
  <div v-else class="workshop">
    <h1>Create cheats</h1>
    <p class="introduction">
      Find a value in a running game, turn it into a cheat and try it right away. You need no account until you want to
      publish.
    </p>
    <section>
      <h2>Your cheats</h2>
      <ul v-if="workshop.drafts.length > 0">
        <li v-for="draft in workshop.drafts" :key="draft.game.executable">
          <button class="choice" @click="workshop.open(draft.game.name, draft.game.appId, draft.game.executable)">
            <span class="name">{{ draft.game.name }}</span>
            <span class="details">{{ draft.cheatCount === 1 ? "1 cheat" : `${draft.cheatCount} cheats` }}</span>
          </button>
        </li>
      </ul>
      <p v-else class="hint">
        You have not made any cheats yet. Choose a game on the left and press Create your own cheats, or pick a running
        game below.
      </p>
    </section>
    <section>
      <h2>Running games</h2>
      <ul v-if="workshop.programs.length > 0">
        <li v-for="program in workshop.programs" :key="program">
          <button class="choice" @click="workshop.open(program.replace(/\.exe$/i, ''), 0, program)">
            <span class="name">{{ program }}</span>
          </button>
        </li>
      </ul>
      <p v-else class="hint">Games appear here once they are running. Only games made for Windows are supported.</p>
    </section>
    <AccountPanel :account="account" />
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.workshop {
  position: relative;
  display: grid;
  gap: 32px;
  padding: 44px $gutter $gutter;
}

h1 {
  @include page-title;
}

h2 {
  @include section-title;
}

.introduction {
  max-width: 62ch;
  margin-top: -16px;
  font-size: 16px;
}

ul {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
}

.choice {
  @include carbon-weave;
  @include ring($line);

  display: grid;
  width: 100%;
  padding: 14px 18px;
  border-radius: 4px;
  text-align: left;

  &:hover {
    @include ring($neon);
  }
}

.name {
  overflow: hidden;
  font-size: 16px;
  font-weight: 680;
  text-overflow: ellipsis;
}

.details,
.hint {
  max-width: 66ch;
  color: $muted;
}
</style>
