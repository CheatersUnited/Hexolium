<script setup lang="ts">
import { ref } from "vue";
import { Kind, Mode, Resolution, ValueType, type Entry } from "../useWorkshop";

const props = defineProps<{ entry: Entry; busy: boolean }>();
const emit = defineEmits<{ save: [entry: Entry]; cancel: [] }>();
const draft = ref<Entry>({ ...props.entry, additional: props.entry.additional.map((part) => ({ ...part })) });
const pointers = ref(props.entry.pointers.map(formatOffset).join(", "));
const offset = ref(formatOffset(props.entry.offset));
const minimum = ref<number | "">(props.entry.minimum ?? "");
const maximum = ref<number | "">(props.entry.maximum ?? "");
const problem = ref("");
const manual = props.entry.signature === "" && props.entry.hash === "";
const isFixed = props.entry.hash !== "";
const isValue = props.entry.kind === Kind.ValueKind;

const modes = [
  { value: Mode.Freeze, label: "Hold the number while switched on" },
  { value: Mode.AtLeast, label: "Never let it fall below the number" },
  { value: Mode.AtMost, label: "Never let it rise above the number" },
  { value: Mode.Set, label: "Write the number once" },
  { value: Mode.Add, label: "Add the number once" },
];

const types = Object.values(ValueType).filter((type) => type !== ValueType.$zero);

function formatOffset(offset: number): string {
  return `${offset < 0 ? "-" : ""}0x${Math.abs(offset).toString(16).toUpperCase()}`;
}

function parseOffset(text: string): number {
  const match = /^(-?)(0x[0-9a-f]+|\d+)$/i.exec(text.trim());
  if (!match) {
    throw new Error(`"${text.trim()}" is not an offset. Write 708 or 0x2C4.`);
  }

  return Number(match[2]) * (match[1] ? -1 : 1);
}

function save() {
  try {
    emit("save", {
      ...draft.value,
      offset: parseOffset(offset.value),
      pointers: pointers.value.trim() === "" ? [] : pointers.value.split(",").map(parseOffset),
      minimum: minimum.value === "" ? null : minimum.value,
      maximum: maximum.value === "" ? null : maximum.value,
    });
    problem.value = "";
  } catch (error) {
    problem.value = (error as Error).message;
  }
}
</script>

<template>
  <form class="panel" @submit.prevent="save">
    <h2>{{ entry.id ? "Edit cheat" : "Describe the cheat" }}</h2>
    <div class="grid">
      <label>
        <span>Name</span>
        <input v-model="draft.name" class="field" maxlength="100" placeholder="Infinite health" required v-focus />
      </label>
      <label>
        <span>Category</span>
        <input v-model="draft.category" class="field" maxlength="100" placeholder="Player" />
      </label>
      <label class="wide">
        <span>What does it do?</span>
        <input v-model="draft.description" class="field" maxlength="500" :placeholder="isValue ? 'Keeps your health at the chosen number.' : 'Attacks no longer hurt you.'" />
      </label>
      <template v-if="isValue">
        <label>
          <span>Behavior</span>
          <select v-model="draft.mode" class="field">
            <option v-for="mode in modes" :key="mode.value" :value="mode.value">{{ mode.label }}</option>
          </select>
        </label>
        <label>
          <span>Suggested number</span>
          <input v-model.number="draft.default" class="field" type="number" step="any" required />
        </label>
        <label>
          <span>Smallest allowed number</span>
          <input v-model.number="minimum" class="field" type="number" step="any" placeholder="No limit" />
        </label>
        <label>
          <span>Largest allowed number</span>
          <input v-model.number="maximum" class="field" type="number" step="any" placeholder="No limit" />
        </label>
      </template>
    </div>

    <fieldset v-for="(part, index) in draft.additional.filter((candidate) => candidate.kind === Kind.ValueKind)" :key="index">
      <legend>Also changes {{ part.name }}</legend>
      <div class="grid">
        <label>
          <span>Behavior</span>
          <select v-model="part.mode" class="field">
            <option v-for="mode in modes" :key="mode.value" :value="mode.value">{{ mode.label }}</option>
          </select>
        </label>
        <label>
          <span>Number, players cannot change it</span>
          <input v-model.number="part.default" class="field" type="number" step="any" required />
        </label>
      </div>
    </fieldset>
    <p v-if="isFixed" class="warned">
      No signature leads to this place. The cheat only works with the current version of the game and has to be renewed after an update.
    </p>
    <details :open="manual">
      <summary>Technical details</summary>
      <div class="grid">
        <label v-if="!isFixed" class="wide">
          <span>Signature, ?? stands for any byte</span>
          <input v-model="draft.signature" class="field code" placeholder="8B 0D ?? ?? ?? ?? 85 C9 74 05" required />
        </label>
        <label>
          <span>Offset from the start of the {{ isFixed ? "module" : "signature" }}</span>
          <input v-model="offset" class="field code" required />
        </label>
        <label>
          <span>Module, empty for the game itself</span>
          <input v-model="draft.module" class="field code" placeholder="engine.dll" :readonly="isFixed" />
        </label>
        <template v-if="isValue">
          <label>
            <span>What is at that place</span>
            <select v-model="draft.resolution" class="field">
              <option :value="Resolution.Direct">The value itself</option>
              <option :value="Resolution.Absolute">An address (32 bit games)</option>
              <option :value="Resolution.Relative">A distance to the address (64 bit games)</option>
            </select>
          </label>
          <label v-if="draft.resolution === Resolution.Relative">
            <span>Bytes of the instruction after the distance</span>
            <input v-model.number="draft.trailingBytes" class="field code" type="number" min="0" required />
          </label>
          <label>
            <span>Pointer offsets, separated by commas</span>
            <input v-model="pointers" class="field code" placeholder="0x30, 0x2C4" />
          </label>
          <label>
            <span>Value type</span>
            <select v-model="draft.type" class="field">
              <option v-for="type in types" :key="type" :value="type">{{ type }}</option>
            </select>
          </label>
        </template>
        <template v-else>
          <label>
            <span>Original bytes</span>
            <input v-model="draft.original" class="field code" placeholder="29 41 10" required />
          </label>
          <label>
            <span>Replacement bytes, same length</span>
            <input v-model="draft.replacement" class="field code" placeholder="90 90 90" required />
          </label>
        </template>
      </div>
    </details>
    <p v-if="problem" class="warned" role="alert">{{ problem }}</p>
    <div class="actions">
      <button class="primary" :disabled="busy">Save cheat</button>
      <button type="button" class="quiet" @click="emit('cancel')">Cancel</button>
    </div>
  </form>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.panel {
  @include panel;

  display: grid;
  gap: 20px;
}

h2 {
  font-size: 21px;
  font-stretch: 118%;
  font-weight: 750;
}

.grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 16px;
}

fieldset {
  min-width: 0;
  padding: 0;
  border: 0;
}

legend {
  margin-bottom: 10px;
  padding: 0;
  font-weight: 650;
}

.wide {
  grid-column: 1 / -1;
}

label {
  display: grid;
  align-content: end;
  gap: 5px;
  min-width: 0;
  font-size: 14px;

  span {
    color: $muted;
  }
}

.code {
  font-family: ui-monospace, monospace;
  font-size: 14px;
}

summary {
  padding: 4px 0;
  color: $muted;
  font-weight: 650;
  cursor: pointer;

  &:hover {
    color: $text;
  }
}

details[open] summary {
  margin-bottom: 12px;
}

.actions {
  display: flex;
  gap: 10px;
}

.warned {
  @include warning;
}
</style>
