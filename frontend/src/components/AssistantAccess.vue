<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { Clipboard } from "@wailsio/runtime";
import * as Assistant from "../../bindings/github.com/CheatersUnited/Hexolium/internal/assistant/service";
import type { State } from "../../bindings/github.com/CheatersUnited/Hexolium/internal/assistant/models";
import HexSwitch from "./HexSwitch.vue";

const props = defineProps<{ attempt: (action: () => Promise<unknown>) => Promise<void> }>();
const state = ref<State | null>(null);
const copied = ref("");

const texts = computed(() => [
  {
    label: "Copy command for Claude Code",
    text: `claude mcp add --transport http hexolium ${state.value?.address} --header "Authorization: Bearer ${state.value?.token}"`,
  },
  {
    label: "Copy configuration for other programs",
    text: JSON.stringify(
      { mcpServers: { hexolium: { type: "http", url: state.value?.address, headers: { Authorization: `Bearer ${state.value?.token}` } } } },
      null,
      2,
    ),
  },
]);

function toggle() {
  copied.value = "";
  props.attempt(async () => (state.value = await Assistant.SetEnabled(!state.value?.enabled)));
}

function copy(label: string, text: string) {
  props.attempt(async () => {
    await Clipboard.SetText(text);
    copied.value = label;
  });
}

onMounted(() => props.attempt(async () => (state.value = await Assistant.State())));
</script>

<template>
  <li class="setting">
    <HexSwitch label="Access for AI assistants" :active="state?.enabled === true" :disabled="state === null" @toggle="toggle" />
    <div class="description">
      <h3>Access for AI assistants</h3>
      <p>
        Lets an assistant on this computer search values and create cheats with you through MCP. It can change the memory
        of the open game, but it cannot publish or delete cheats.
      </p>
      <template v-if="state?.enabled">
        <p>Reachable at {{ state.address }}. The access key is part of the copied text. Switching the access off makes the key invalid.</p>
        <div class="copies">
          <button v-for="entry in texts" :key="entry.label" @click="copy(entry.label, entry.text)">
            {{ copied === entry.label ? "Copied" : entry.label }}
          </button>
        </div>
      </template>
    </div>
  </li>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.setting {
  @include setting-row;
}

.description {
  @include setting-description;
}

.copies {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin: 12px 0 6px;

  button {
    @include quiet-button;
  }
}
</style>
