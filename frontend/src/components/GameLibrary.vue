<script setup lang="ts">
import { computed, ref } from "vue";
import type { Game } from "../useTrainer";
import logo from "../logo.png";

const props = defineProps<{ games: Game[]; running: string }>();
const selectedKey = defineModel<string>({ required: true });
const query = ref("");

const groups = computed(() => {
  const matching = props.games.filter((game) => game.name.toLowerCase().includes(query.value.trim().toLowerCase()));
  return [
    { title: "Ready to play", games: matching.filter((game) => game.cheats.length > 0) },
    { title: "No cheats yet", games: matching.filter((game) => game.cheats.length === 0) },
  ].filter((group) => group.games.length > 0);
});
</script>

<template>
  <nav class="library" aria-label="Games">
    <header class="brand">
      <img :src="logo" alt="" width="32" height="32" />
      <span>Hexolium</span>
    </header>
    <input v-model="query" class="search" type="search" placeholder="Search games" aria-label="Search games" />
    <div class="groups">
      <section v-for="group in groups" :key="group.title">
        <h2>{{ group.title }}</h2>
        <ul>
          <li v-for="game in group.games" :key="game.key">
            <button
              class="entry"
              :class="{ selected: game.key === selectedKey, unsupported: game.cheats.length === 0 }"
              :aria-current="game.key === selectedKey"
              @click="selectedKey = game.key"
            >
              <img v-if="game.artwork.includes('cover')" :src="`/artwork/${game.appId}/cover`" alt="" loading="lazy" />
              <span v-else class="placeholder" />
              <span class="name">{{ game.name }}</span>
              <span v-if="running !== '' && game.executable === running" class="running">Running</span>
            </button>
          </li>
        </ul>
      </section>
      <p v-if="groups.length === 0" class="nothing">No game matches your search.</p>
    </div>
  </nav>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.library {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: $raised;
}

.brand {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 18px 16px 14px;
  font-size: 19px;
  font-stretch: 115%;
  font-weight: 700;
}

.search {
  margin: 0 16px 8px;
  padding: 8px 12px;
  border: 1px solid $line;
  border-radius: 6px;
  background: $ground;

  &::placeholder {
    color: $muted;
  }
}

.groups {
  flex: 1;
  padding: 0 8px 16px;
  overflow-y: auto;
}

h2 {
  padding: 16px 8px 6px;
  color: $muted;
  font-size: 13px;
  font-weight: 500;
}

.entry {
  display: flex;
  align-items: center;
  gap: 12px;
  width: 100%;
  padding: 6px 8px;
  border-radius: 6px;
  text-align: left;

  &:hover {
    background: rgba($line, 0.5);
  }

  &.selected {
    background: $line;
  }

  img,
  .placeholder {
    flex: none;
    width: 30px;
    height: 45px;
    border-radius: 3px;
    background: $line;
    object-fit: cover;
  }

  &.unsupported:not(.selected) {
    color: $muted;

    img {
      opacity: 0.6;
    }
  }
}

.name {
  flex: 1;
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-height: 1.25;
}

.running {
  color: $active;
  font-size: 13px;
  font-weight: 600;
}

.nothing {
  padding: 16px 8px;
  color: $muted;
}
</style>
