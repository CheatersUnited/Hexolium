<script setup lang="ts">
import { computed, ref } from "vue";
import type { Page } from "../page";
import { isSameGame, type Game } from "../useTrainer";
import StarButton from "./StarButton.vue";
import logo from "../logo.png";

const props = defineProps<{ games: Game[]; running: string }>();
defineEmits<{ favorite: [game: Game, favorite: boolean] }>();
const selectedKey = defineModel<string>({ required: true });
const page = defineModel<Page>("page", { required: true });
const query = ref("");

function select(key: string) {
  selectedKey.value = key;
  page.value = "game";
}

const groups = computed(() => {
  const matching = props.games.filter((game) => game.name.toLowerCase().includes(query.value.trim().toLowerCase()));
  return [
    { title: "Favorites", games: matching.filter((game) => game.favorite) },
    { title: "Ready to play", games: matching.filter((game) => !game.favorite && game.cheats.length > 0 && game.installed) },
    { title: "Not installed", games: matching.filter((game) => !game.favorite && game.cheats.length > 0 && !game.installed) },
    { title: "No cheats yet", games: matching.filter((game) => !game.favorite && game.cheats.length === 0) },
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
              :class="{ selected: page === 'game' && game.key === selectedKey, unsupported: game.cheats.length === 0 }"
              :aria-current="page === 'game' && game.key === selectedKey"
              @click="select(game.key)"
            >
              <img v-if="game.artwork.includes('cover')" :src="`/artwork/${game.appId}/cover`" alt="" loading="lazy" />
              <span v-else class="placeholder" />
              <span class="title">
                <span class="name">{{ game.name }}</span>
                <span v-if="isSameGame(game.executable, running)" class="running">Running</span>
              </span>
            </button>
            <StarButton
              class="favorite"
              :class="{ kept: game.favorite }"
              :label="game.favorite ? `Remove ${game.name} from favorites` : `Add ${game.name} to favorites`"
              :active="game.favorite"
              @toggle="$emit('favorite', game, !game.favorite)"
            />
          </li>
        </ul>
      </section>
      <p v-if="groups.length === 0" class="nothing">No game matches your search.</p>
    </div>
    <slot name="notice" />
    <footer>
      <button
        class="entry"
        :class="{ selected: page === 'workshop' }"
        :aria-current="page === 'workshop'"
        @click="page = 'workshop'"
      >
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
          <path d="M7 3.3h10l5 8.7-5 8.7H7L2 12z" />
          <path d="M12 8v8M8 12h8" />
        </svg>
        <span class="name">Create cheats</span>
      </button>
      <button
        class="entry"
        :class="{ selected: page === 'settings' }"
        :aria-current="page === 'settings'"
        @click="page = 'settings'"
      >
        <svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true">
          <path d="M7 3.3h10l5 8.7-5 8.7H7L2 12z" />
          <circle cx="12" cy="12" r="3.4" />
        </svg>
        <span class="name">Settings</span>
      </button>
    </footer>
  </nav>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.library {
  position: relative;
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: linear-gradient(170deg, rgba($carbon-light, 0.86), rgba($ground, 0.9) 60%);

  &::after {
    position: absolute;
    inset: 0 0 0 auto;
    width: 1px;
    background: linear-gradient($lime, $green 30%, $cyan 60%, transparent);
    opacity: 0.55;
    content: "";
  }
}

.brand {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 22px 20px 18px;
  font-size: 21px;
  font-stretch: 122%;
  font-weight: 780;

  img {
    width: 38px;
    height: 38px;
    filter: drop-shadow(0 0 12px rgba($green, 0.55));
  }
}

.search {
  margin: 0 20px 8px;
  padding: 9px 13px;
  border: 1px solid $line;
  border-radius: 4px;
  background: rgba(#000, 0.45);

  &::placeholder {
    color: $muted;
  }

  &:focus {
    border-color: $green;
    outline: none;
    box-shadow: 0 0 18px rgba($green, 0.22);
  }
}

.groups {
  flex: 1;
  padding: 0 12px 16px;
  overflow-y: auto;
}

h2 {
  padding: 18px 8px 8px;
  color: $muted;
  font-size: 13px;
  font-weight: 500;
}

li {
  position: relative;
}

.favorite {
  position: absolute;
  top: calc(50% - 17px);
  right: 6px;
  opacity: 0;

  &.kept,
  &:focus-visible,
  li:hover & {
    opacity: 1;
  }
}

li .entry {
  padding-right: 42px;
}

.entry {
  display: flex;
  align-items: center;
  gap: 13px;
  width: 100%;
  padding: 7px 10px 7px 8px;
  border-radius: 4px;
  text-align: left;

  &:hover {
    background: rgba(#fff, 0.05);
  }

  &.selected {
    @include ring(linear-gradient(100deg, $lime, $green 30%, rgba($cyan, 0.15)));

    background: linear-gradient(100deg, rgba($lime, 0.16), rgba($cyan, 0.05) 70%);
  }

  img,
  .placeholder {
    flex: none;
    width: 32px;
    height: 48px;
    border-radius: 2px;
    background: $line;
    object-fit: cover;
  }

  &.unsupported:not(.selected) {
    color: $muted;

    img {
      filter: grayscale(0.8) brightness(0.7);
    }
  }
}

.title {
  flex: 1;
  min-width: 0;
}

.name {
  overflow: hidden;
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  line-height: 1.25;
}

footer {
  padding: 10px 12px;
  border-top: 1px solid $line;

  .entry {
    padding: 11px 14px;
  }

  svg {
    fill: none;
    stroke: currentcolor;
    stroke-width: 1.8;
  }
}

.running {
  background: $neon;
  background-clip: text;
  color: transparent;
  font-size: 13px;
  font-weight: 700;
}

.nothing {
  padding: 16px 8px;
  color: $muted;
}
</style>
