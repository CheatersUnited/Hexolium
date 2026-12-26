<script setup lang="ts">
import { computed } from "vue";
import type { State } from "../../bindings/github.com/CheatersUnited/Hexolium/catalyst/engine/models";
import type { Cheat } from "../useTrainer";
import HexSwitch from "./HexSwitch.vue";
import HotkeyField from "./HotkeyField.vue";
import ValueField from "./ValueField.vue";

const props = defineProps<{ cheat: Cheat; credited: boolean; connected: boolean; state?: State }>();
defineEmits<{ activate: [active: boolean]; value: [value: number]; hotkey: [hotkey: string] }>();

const usable = computed(() => props.connected && props.state?.available === true);
const active = computed(() => props.state?.active === true);

const notice = computed(() => {
  if (!props.connected || !props.state) {
    return "";
  }

  if (!props.state.available) {
    return "Not available in this game version, or the game is still loading.";
  }

  return active.value && props.state.problem ? "Waiting until your character is in the game." : "";
});
</script>

<template>
  <li class="row" :class="{ active }">
    <div class="frame">
      <div class="panel">
        <HexSwitch v-if="!cheat.momentary" :label="cheat.name" :active="active" :disabled="!usable" @toggle="$emit('activate', !active)" />
        <button v-else class="apply" :disabled="!usable" @click="$emit('activate', true)">Apply</button>
        <div class="description">
          <h3>{{ cheat.name }} <span v-if="credited" class="creator">by {{ cheat.creator }}</span></h3>
          <p v-if="notice" class="notice">{{ notice }}</p>
          <p v-else-if="cheat.description">{{ cheat.description }}</p>
        </div>
        <ValueField v-if="cheat.value" :label="`Value for ${cheat.name}`" :value="cheat.value" @change="(value) => $emit('value', value)" />
        <HotkeyField :label="cheat.name" :hotkey="cheat.hotkey" @change="(hotkey) => $emit('hotkey', hotkey)" />
      </div>
    </div>
  </li>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.row {
  transition: filter 400ms;
}

.frame {
  @include chamfer(16px);

  padding: 1px;
  background: linear-gradient(120deg, #3a474c, $line 40%, #1a2124);
}

.panel {
  @include chamfer(15.6px);
  @include carbon-weave;

  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 88px;
  padding: 14px 22px 14px 20px;
}

.active {
  filter: drop-shadow(0 0 16px rgba($green, 0.28));

  .frame {
    padding: 2px;
    background: $neon-orbit;
    animation: orbit 5s linear infinite;
  }

  .panel {
    background-image:
      linear-gradient(100deg, rgba($lime, 0.13), rgba($cyan, 0.05) 45%, transparent 75%),
      repeating-linear-gradient(45deg, rgba(#fff, 0.022) 0 2px, transparent 2px 4px),
      repeating-linear-gradient(-45deg, rgba(#000, 0.4) 0 2px, transparent 2px 4px);
  }
}

.description {
  flex: 1;
  min-width: 0;

  p {
    max-width: 60ch;
    color: $muted;
    font-size: 14px;
  }

  .notice {
    @include warning;
  }
}

h3 {
  font-size: 17px;
  font-stretch: 106%;
  font-weight: 680;
}

.creator {
  color: $muted;
  font-size: 14px;
  font-stretch: 100%;
  font-weight: 500;
}

.apply {
  @include ring($neon);

  width: 64px;
  padding: 9px 0;
  border-radius: 4px;
  font-weight: 700;

  &:hover:enabled {
    background: rgba($green, 0.14);
  }

  &:disabled {
    color: $muted;

    &::before {
      background: $line;
    }
  }
}

@media (max-width: 1000px) {
  .panel {
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: 14px 16px;
  }

  .description {
    flex-basis: calc(100% - 84px);
  }
}
</style>
