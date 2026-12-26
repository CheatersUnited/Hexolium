<script setup lang="ts">
import { computed } from "vue";
import type { Donation, Game, Pack } from "../useTrainer";
import StarButton from "./StarButton.vue";
import VerifiedMark from "./VerifiedMark.vue";

const props = defineProps<{ game: Game }>();
defineEmits<{
  select: [pack: Pack];
  favorite: [pack: Pack, favorite: boolean];
  donate: [pack: Pack, donation: Donation];
}>();

const chosen = computed(() => props.game.packs.find((pack) => pack.id === props.game.packId) ?? null);
const dates = new Intl.DateTimeFormat("en", { dateStyle: "medium" });

function describe(pack: Pack): string {
  const count = pack.cheatCount === 1 ? "1 cheat" : `${pack.cheatCount} cheats`;
  switch (pack.origin) {
    case "local":
      return `${count} from your computer`;
    case "bundled":
      return `${count} included with Hexolium`;
    default:
      return `${count}, updated ${dates.format(new Date(pack.updatedAt!))}`;
  }
}
</script>

<template>
  <section class="creators">
    <h2 id="creators-title">{{ game.packs.length > 1 ? "Whose cheats do you want to use?" : "Cheats by" }}</h2>
    <ul role="radiogroup" aria-labelledby="creators-title">
      <li v-for="pack in game.packs" :key="pack.id" class="frame" :class="{ chosen: pack.id === game.packId && game.packs.length > 1 }">
        <div class="card">
          <button class="choice" role="radio" :aria-checked="pack.id === game.packId" @click="$emit('select', pack)">
            <span class="heading">
              <span class="name">{{ pack.creator }}</span>
              <VerifiedMark v-if="pack.verified" />
              <span v-else-if="pack.origin === 'online'" class="unverified">Not verified</span>
            </span>
            <span class="details">{{ describe(pack) }}</span>
          </button>
          <StarButton
            v-if="pack.origin !== 'local'"
            :label="pack.favorite ? `Remove ${pack.creator} from favorites` : `Prefer cheats by ${pack.creator}`"
            :active="pack.favorite"
            @toggle="$emit('favorite', pack, !pack.favorite)"
          />
        </div>
      </li>
    </ul>
    <p v-if="chosen?.origin === 'online' && !chosen.verified" class="caution">
      Nobody has checked these cheats yet. Only use them if you trust {{ chosen.creator }}.
    </p>
    <div v-if="chosen && chosen.donations.length > 0" class="support">
      <span>Support {{ chosen.creator }}</span>
      <button v-for="donation in chosen.donations" :key="donation.provider" @click="$emit('donate', chosen, donation)">
        {{ donation.name }}
      </button>
    </div>
  </section>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.creators {
  position: relative;
  padding: 0 $gutter 32px;
}

h2 {
  padding-bottom: 12px;
  font-size: 19px;
  font-stretch: 118%;
  font-weight: 700;
  text-shadow: 0 1px 12px #000;
}

ul {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(260px, 1fr));
  gap: 10px;
}

.frame {
  @include chamfer(12px);

  padding: 1px;
  background: $line;

  &:hover {
    background: #46545a;
  }

  &.chosen {
    padding: 2px;
    background: $neon;
  }
}

.card {
  @include chamfer(11.6px);
  @include carbon-weave;

  display: flex;
  align-items: center;
  height: 100%;
  padding-right: 10px;
}

.chosen .card {
  background-image:
    linear-gradient(100deg, rgba($lime, 0.15), rgba($cyan, 0.06) 70%),
    repeating-linear-gradient(45deg, rgba(#fff, 0.022) 0 2px, transparent 2px 4px),
    repeating-linear-gradient(-45deg, rgba(#000, 0.4) 0 2px, transparent 2px 4px);
}

.choice {
  display: grid;
  flex: 1;
  min-width: 0;
  padding: 12px 8px 12px 18px;
  text-align: left;

  &:focus-visible {
    outline-offset: -4px;
  }
}

.heading {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.unverified {
  @include warning;

  flex: none;
  font-size: 13px;
  font-weight: 600;
}

.caution {
  @include warning;

  margin-top: 14px;
  font-weight: 600;
  text-shadow: 0 1px 12px #000;
}

.name {
  overflow: hidden;
  font-size: 16px;
  font-stretch: 106%;
  font-weight: 680;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.details {
  color: $muted;
  font-size: 13px;
}

.support {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
  margin-top: 14px;
  text-shadow: 0 1px 12px #000;

  span {
    margin-right: 6px;
    font-weight: 600;
  }

  button {
    @include ring($neon);

    padding: 6px 14px;
    border-radius: 4px;
    background: rgba($carbon, 0.8);
    font-size: 14px;
    font-weight: 600;

    &:hover {
      background: rgba($green, 0.16);
    }
  }
}
</style>
