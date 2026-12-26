<script setup lang="ts">
import { computed, ref } from "vue";
import { Kind, ValueType, type Entry, type ImportResult, type Table, type WorkshopModel } from "../useWorkshop";

const props = defineProps<{ workshop: WorkshopModel }>();
const emit = defineEmits<{ create: [entry: Entry]; done: [] }>();

const address = ref("");
const offsets = ref("");
const type = ref<ValueType>(ValueType.Int32);
const table = ref<Table | null>(null);
const chosen = ref<number[]>([]);
const result = ref<ImportResult | null>(null);

const types = [
  { value: ValueType.Int32, label: "4 Bytes" },
  { value: ValueType.Float32, label: "Float" },
  { value: ValueType.Float64, label: "Double" },
  { value: ValueType.Int64, label: "8 Bytes" },
  { value: ValueType.Int16, label: "2 Bytes" },
  { value: ValueType.Uint8, label: "Byte" },
];

const usable = computed(() => (table.value?.entries ?? []).flatMap((entry, index) => (entry.problem ? [] : [index])));
const allChosen = computed(() => chosen.value.length === usable.value.length);

async function locate() {
  const entry = await props.workshop.locateAddress(address.value, offsets.value, type.value);
  if (entry) {
    emit("create", entry);
  }
}

async function open() {
  const opened = await props.workshop.openTable();
  if (opened) {
    table.value = opened;
    chosen.value = [...usable.value];
    result.value = null;
  }
}

async function take() {
  const imported = await props.workshop.importTable(chosen.value);
  if (imported) {
    result.value = imported;
    table.value = null;
  }
}

function count(number: number): string {
  return `${number} ${number === 1 ? "cheat" : "cheats"}`;
}
</script>

<template>
  <div class="sources">
    <p v-if="!workshop.connected" class="panel">Start the game to continue. Hexolium looks up every address in the running game.</p>

    <section class="panel">
      <h2>Enter an address</h2>
      <p>
        Hexolium looks for a signature that also finds the place after an update of the game. If there is none, the cheat
        only works with this version. The address of a found value works too, as long as the game is still running.
      </p>
      <form @submit.prevent="locate">
        <label class="wide">
          <span>Address, as Cheat Engine shows it</span>
          <input v-model="address" class="field code" placeholder="game.exe+1A2B3C" required spellcheck="false" v-focus />
        </label>
        <label>
          <span>Pointer offsets, in Cheat Engine from bottom to top</span>
          <input v-model="offsets" class="field code" placeholder="30, 2C4" spellcheck="false" />
        </label>
        <label>
          <span>Type</span>
          <select v-model="type" class="field">
            <option v-for="candidate in types" :key="candidate.value" :value="candidate.value">{{ candidate.label }}</option>
          </select>
        </label>
        <button class="primary" :disabled="!workshop.connected || workshop.busy !== ''">Look up</button>
      </form>
    </section>

    <section class="panel">
      <h2>Import a table</h2>
      <template v-if="result">
        <p role="status">{{ result.imported > 0 ? `${count(result.imported)} imported.` : "Nothing was imported." }}</p>
        <p v-if="result.imported > 0">Compare every number with the game before you publish. A table can be made for another version.</p>
        <ul v-if="result.failed.length > 0">
          <li v-for="(failure, index) in result.failed" :key="index">
            <span class="text">
              <strong>{{ failure.name }}</strong>
              <span class="warned">{{ failure.problem }}</span>
            </span>
          </li>
        </ul>
        <div class="actions">
          <button class="primary" @click="emit('done')">Show my cheats</button>
          <button class="quiet" @click="open">Open another table</button>
        </div>
      </template>
      <template v-else-if="table">
        <p>{{ table.name }} contains {{ usable.length }} of {{ table.entries.length }} entries Hexolium can take over.</p>
        <ul>
          <li v-for="(entry, index) in table.entries" :key="index">
            <label class="choice" :class="{ unusable: entry.problem }">
              <input v-model="chosen" type="checkbox" :value="index" :disabled="entry.problem !== ''" />
              <span class="text">
                <strong>{{ entry.name }}</strong>
                <span v-if="entry.problem" class="warned">{{ entry.problem }}</span>
                <span v-else class="kind">{{ entry.category ? `${entry.category}, ` : "" }}{{ entry.kind === Kind.PatchKind ? "code change" : "value" }}</span>
              </span>
            </label>
          </li>
        </ul>
        <div class="actions">
          <button class="primary" :disabled="!workshop.connected || workshop.busy !== '' || chosen.length === 0" @click="take">
            Import {{ count(chosen.length) }}
          </button>
          <button v-if="usable.length > 0" class="quiet" @click="chosen = allChosen ? [] : [...usable]">
            {{ allChosen ? "Choose none" : "Choose all" }}
          </button>
          <button class="quiet" @click="open">Open another table</button>
        </div>
      </template>
      <template v-else>
        <p>
          Takes over addresses, pointers and scripts that only replace bytes. Scripts with their own code and Lua stay out,
          because Hexolium never runs code from others.
        </p>
        <div class="actions">
          <button class="quiet" :disabled="workshop.busy !== ''" @click="open">Open a .CT file</button>
        </div>
      </template>
    </section>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.sources,
section {
  display: grid;
  gap: 16px;
}

.panel {
  @include panel;
}

h2 {
  font-size: 21px;
  font-stretch: 118%;
  font-weight: 750;
}

p {
  max-width: 68ch;
  color: $muted;
}

form {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 16px;
}

.wide {
  grid-column: 1 / -1;
}

form label {
  display: grid;
  align-content: end;
  gap: 5px;
  font-size: 14px;

  span {
    color: $muted;
  }
}

form .primary {
  justify-self: start;
}

.code {
  font-family: ui-monospace, monospace;
  font-size: 14px;
}

li {
  padding: 10px 0;
  border-top: 1px solid $line;
}

.choice {
  display: flex;
  align-items: center;
  gap: 14px;

  &.unusable strong {
    color: $muted;
  }

  input {
    flex: none;
    width: 18px;
    height: 18px;
    accent-color: $green;
  }
}

.text {
  display: grid;
  min-width: 0;
  overflow-wrap: anywhere;
}

.kind::first-letter,
.warned::first-letter {
  text-transform: uppercase;
}

.kind {
  color: $muted;
  font-size: 14px;
}

.warned {
  @include warning;

  font-size: 14px;
}

.actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
</style>
