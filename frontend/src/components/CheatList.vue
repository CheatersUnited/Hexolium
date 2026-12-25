<script setup lang="ts">
import { computed } from "vue";
import { Phase, type Cheat, type Game, type Session } from "../useTrainer";
import CheatRow from "./CheatRow.vue";

const props = defineProps<{ game: Game; session: Session | null }>();
defineEmits<{
  activate: [cheat: Cheat, active: boolean];
  value: [cheat: Cheat, value: number];
  hotkey: [cheat: Cheat, hotkey: string];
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
          :connected="connected"
          :state="states.get(cheat.id)"
          @activate="(active) => $emit('activate', cheat, active)"
          @value="(value) => $emit('value', cheat, value)"
          @hotkey="(hotkey) => $emit('hotkey', cheat, hotkey)"
        />
      </ul>
    </section>
    <p v-if="game.cheats.length === 0" class="missing">Nobody has made cheats for this game yet.</p>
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

.missing {
  @include chamfer(16px);
  @include carbon-weave;

  padding: 28px;
  font-size: 16px;
}
</style>
