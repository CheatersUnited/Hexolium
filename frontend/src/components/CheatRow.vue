<script setup lang="ts">
import { computed } from "vue";
import type { State } from "../../bindings/github.com/CheatersUnited/Hexolium/catalyst/engine/models";
import type { Cheat } from "../useTrainer";
import HexSwitch from "./HexSwitch.vue";
import HotkeyField from "./HotkeyField.vue";
import ValueField from "./ValueField.vue";

const props = defineProps<{ cheat: Cheat; connected: boolean; state?: State }>();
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
    <HexSwitch v-if="!cheat.momentary" :label="cheat.name" :active="active" :disabled="!usable" @toggle="$emit('activate', !active)" />
    <button v-else class="apply" :disabled="!usable" @click="$emit('activate', true)">Apply</button>
    <div class="description">
      <h3>{{ cheat.name }}</h3>
      <p v-if="notice" class="notice">{{ notice }}</p>
      <p v-else-if="cheat.description">{{ cheat.description }}</p>
    </div>
    <ValueField v-if="cheat.value" :label="`Value for ${cheat.name}`" :value="cheat.value" @change="(value) => $emit('value', value)" />
    <HotkeyField :label="cheat.name" :hotkey="cheat.hotkey" @change="(hotkey) => $emit('hotkey', hotkey)" />
  </li>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.row {
  display: flex;
  align-items: center;
  gap: 18px;
  padding: 14px 0;
  border-top: 1px solid $line;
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
    color: $warning;
  }
}

h3 {
  font-size: 16px;
  font-weight: 600;
}

.apply {
  width: 56px;
  padding: 7px 0;
  border: 1px solid $muted;
  border-radius: 6px;
  font-weight: 600;

  &:hover:enabled {
    border-color: $active;
  }

  &:disabled {
    border-color: $line;
    color: $muted;
  }
}
</style>
