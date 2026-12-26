<script setup lang="ts">
import { computed } from "vue";
import { Phase, type Cheat, type Game, type Session } from "../useTrainer";
import CheatRow from "./CheatRow.vue";

const props = defineProps<{ game: Game; session: Session | null }>();
defineEmits<{
  activate: [cheat: Cheat, active: boolean];
  value: [cheat: Cheat, value: number];
  hotkey: [cheat: Cheat, hotkey: string];
  settings: [];
  create: [];
}>();

const categories = computed(() => {
  const grouped = new Map<string, Cheat[]>();
  for (const cheat of props.game.cheats) {
    const category = cheat.category || "General";
    grouped.set(category, [...(grouped.get(category) ?? []), cheat]);
  }

  return [...grouped];
});

const connected = computed(() => props.session?.phase === Phase.Connected);
const states = computed(() => new Map(props.session?.cheats.map((state) => [state.id, state])));
</script>

<template>
  <div class="cheats">
    <section v-for="[category, cheats] in categories" :key="category">
      <h2>{{ category }}</h2>
      <ul>
        <CheatRow
          v-for="cheat in cheats"
          :key="cheat.id"
          :cheat="cheat"
          :credited="game.packIds.length > 1"
          :connected="connected"
          :state="states.get(cheat.id)"
          @activate="(active) => $emit('activate', cheat, active)"
          @value="(value) => $emit('value', cheat, value)"
          @hotkey="(hotkey) => $emit('hotkey', cheat, hotkey)"
        />
      </ul>
    </section>
    <div v-if="game.cheats.length === 0 && game.hidden > 0" class="missing">
      <p>There are only unverified cheats for this game. You can allow them in the settings.</p>
      <button @click="$emit('settings')">Open settings</button>
    </div>
    <p v-else-if="game.cheats.length === 0" class="missing">Nobody has made cheats for this game yet. You can be the first.</p>
    <button v-if="game.installed" class="quiet create" @click="$emit('create')">
      {{ game.packs.some((pack) => pack.origin === "local") ? "Edit your own cheats" : "Create your own cheats" }}
    </button>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.cheats {
  position: relative;
  padding: 0 $gutter $gutter;
}

section + section {
  margin-top: 32px;
}

ul {
  display: grid;
  gap: 10px;
}

h2 {
  padding-bottom: 12px;
  font-size: 19px;
  font-stretch: 118%;
  font-weight: 700;
  text-shadow: 0 1px 12px #000;
}

.create {
  margin-top: 20px;
  background-color: rgba($carbon, 0.7);
}

.missing {
  @include chamfer(16px);
  @include carbon-weave;

  padding: 28px;
  font-size: 16px;

  button {
    @include ring($neon);

    margin-top: 16px;
    padding: 8px 18px;
    border-radius: 4px;
    font-weight: 700;

    &:hover {
      background: rgba($green, 0.14);
    }
  }
}
</style>
