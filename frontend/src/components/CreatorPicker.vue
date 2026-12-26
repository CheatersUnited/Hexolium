<script setup lang="ts">
import { computed } from "vue";
import type { Donation, Game, Pack } from "../useTrainer";
import StarButton from "./StarButton.vue";
import VerifiedMark from "./VerifiedMark.vue";

const props = defineProps<{ game: Game }>();
defineEmits<{
  select: [packIds: string[]];
  favorite: [pack: Pack, favorite: boolean];
  donate: [pack: Pack, donation: Donation];
}>();

const used = computed(() => props.game.packIds.flatMap((id) => props.game.packs.find((pack) => pack.id === id) ?? []));
const merged = computed(() => used.value.length > 1);
const unchecked = computed(() => used.value.filter((pack) => pack.origin === "online" && !pack.verified).map((pack) => pack.creator));
const dates = new Intl.DateTimeFormat("en", { dateStyle: "medium" });

function isUsed(pack: Pack): boolean {
  return props.game.packIds.includes(pack.id);
}

function withFirst(pack: Pack): string[] {
  return isUsed(pack) ? [pack.id, ...without(pack)] : [pack.id];
}

function without(pack: Pack): string[] {
  return props.game.packIds.filter((id) => id !== pack.id);
}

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
    <p v-if="game.packs.length > 1" class="explanation">
      {{ merged ? `If a name appears twice, the cheat by ${used[0].creator} is used. Click another creator to put them first.` : "Choose one creator or merge the cheats of several." }}
    </p>
    <ul aria-labelledby="creators-title">
      <li v-for="pack in game.packs" :key="pack.id" class="frame" :class="{ chosen: isUsed(pack) && game.packs.length > 1 }">
        <div class="card">
          <button class="choice" :aria-pressed="isUsed(pack)" @click="$emit('select', withFirst(pack))">
            <span class="heading">
              <span class="name">{{ pack.creator }}</span>
              <VerifiedMark v-if="pack.verified" />
              <span v-else-if="pack.origin === 'online'" class="unverified">Not verified</span>
            </span>
            <span class="details">{{ describe(pack) }}</span>
          </button>
          <span v-if="merged && pack.id === game.packIds[0]" class="first">First</span>
          <button v-else-if="merged && isUsed(pack)" class="quiet merge" :aria-label="`Remove cheats by ${pack.creator}`" @click="$emit('select', without(pack))">Remove</button>
          <button v-else-if="!isUsed(pack)" class="quiet merge" :aria-label="`Merge with cheats by ${pack.creator}`" @click="$emit('select', [...game.packIds, pack.id])">Merge</button>
          <StarButton
            v-if="pack.origin !== 'local'"
            :label="pack.favorite ? `Remove ${pack.creator} from favorites` : `Prefer cheats by ${pack.creator}`"
            :active="pack.favorite"
            @toggle="$emit('favorite', pack, !pack.favorite)"
          />
        </div>
      </li>
    </ul>
    <details v-if="game.leftOut.length > 0">
      <summary>{{ game.leftOut.length === 1 ? "1 cheat with the same name is left out" : `${game.leftOut.length} cheats with the same name are left out` }}</summary>
      <p v-for="(cheat, index) in game.leftOut" :key="index">{{ cheat.name }} by {{ cheat.creator }}</p>
    </details>
    <p v-if="unchecked.length > 0" class="caution">
      Nobody has checked the cheats by {{ unchecked.join(", ") }} yet. Only use them if you trust the creator.
    </p>
    <template v-for="pack in used" :key="pack.id">
      <div v-if="pack.donations.length > 0" class="support">
        <span>Support {{ pack.creator }}</span>
        <button v-for="donation in pack.donations" :key="donation.provider" @click="$emit('donate', pack, donation)">
          {{ donation.name }}
        </button>
      </div>
    </template>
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
  grid-template-columns: repeat(auto-fill, minmax(min(340px, 100%), 1fr));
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

.explanation {
  margin: -6px 0 14px;
  color: $muted;
  text-shadow: 0 1px 12px #000;
}

.merge {
  flex: none;
  margin-right: 4px;
  padding: 5px 12px;
  font-size: 14px;
}

.first {
  flex: none;
  margin-right: 8px;
  background: $neon;
  background-clip: text;
  color: transparent;
  font-size: 14px;
  font-weight: 700;
}

details {
  margin-top: 14px;
  text-shadow: 0 1px 12px #000;

  p {
    padding: 4px 0 0 18px;
    color: $muted;
  }
}

summary {
  width: fit-content;
  cursor: pointer;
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
