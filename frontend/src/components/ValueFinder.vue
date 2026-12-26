<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { Comparison, ValueType, type Entry, type Match, type WorkshopModel, type Writer } from "../useWorkshop";

const props = defineProps<{ workshop: WorkshopModel }>();
const emit = defineEmits<{ create: [entry: Entry] }>();
const readableMatches = 20;
const refreshPeriod = 600;

const number = ref<number | "">("");
const type = ref<ValueType>(ValueType.$zero);
const hasNumber = ref(true);
const chosen = ref<Match | null>(null);
const trial = ref<number | "">("");
const writers = ref<Writer[] | null>(null);
const pathless = ref(false);
let timer = 0;

const result = computed(() => props.workshop.result);
const listed = computed(() => (result.value && result.value.count <= readableMatches ? result.value.matches : []));
const chosenValue = computed(() => {
  const index = listed.value.findIndex((match) => match.address === chosen.value?.address && match.type === chosen.value?.type);
  return index >= 0 ? props.workshop.values[index] : null;
});

const types = [
  { value: ValueType.$zero, label: "I do not know" },
  { value: ValueType.Int32, label: "Whole number" },
  { value: ValueType.Float32, label: "Decimal number" },
  { value: ValueType.Float64, label: "Precise decimal number" },
  { value: ValueType.Int16, label: "Small whole number (2 bytes)" },
  { value: ValueType.Uint8, label: "Tiny whole number (1 byte)" },
  { value: ValueType.Int64, label: "Large whole number (8 bytes)" },
];

const comparisons = [
  { value: Comparison.Increased, label: "It went up" },
  { value: Comparison.Decreased, label: "It went down" },
  { value: Comparison.Changed, label: "It changed" },
  { value: Comparison.Unchanged, label: "It stayed the same" },
];

watch(hasNumber, (known) => {
  type.value = known ? ValueType.$zero : ValueType.Float32;
});

watch(result, (current) => {
  if (!current) {
    release();
  }
});

function format(value: number | null | undefined): string {
  return value === null || value === undefined ? "Unreadable" : String(Number(value.toFixed(3)));
}

function typeName(match: Match): string {
  return types.find((candidate) => candidate.value === match.type)?.label ?? match.type;
}

async function search() {
  if (result.value) {
    await props.workshop.nextSearch(Comparison.Exact, Number(number.value));
  } else if (hasNumber.value) {
    await props.workshop.startSearch(type.value, Comparison.Exact, Number(number.value));
  } else {
    await props.workshop.startSearch(type.value, Comparison.Unknown, 0);
  }

  number.value = "";
}

function choose(match: Match, value: number | null | undefined) {
  chosen.value = { ...match, value: value ?? match.value };
  trial.value = "";
  writers.value = null;
  pathless.value = false;
}

function release() {
  chosen.value = null;
  writers.value = null;
  pathless.value = false;
}

function write() {
  if (chosen.value && typeof trial.value === "number") {
    props.workshop.writeMatch(chosen.value, trial.value);
  }
}

async function keepValue() {
  if (!chosen.value) {
    return;
  }

  const found = await props.workshop.findPaths(chosen.value);
  if (found.entry) {
    emit("create", { ...found.entry, default: chosenValue.value ?? found.entry.default });
  } else {
    pathless.value = found.finished;
  }
}

async function watchValue() {
  if (chosen.value) {
    writers.value = await props.workshop.findWriters(chosen.value);
  }
}

onMounted(() => (timer = window.setInterval(() => props.workshop.refreshValues(), refreshPeriod)));
onUnmounted(() => window.clearInterval(timer));
</script>

<template>
  <div class="finder">
    <section v-if="!workshop.connected" class="panel">
      <p>The game is not running. Start it to continue. Values move with every start, so the search begins again.</p>
    </section>

    <section v-else-if="!chosen" class="panel">
      <h2>1. Find the value</h2>
      <template v-if="!result">
        <p>Pick something you can change in the game, such as health, ammunition or money.</p>
        <div class="tabs" role="radiogroup" aria-label="Does the game show a number?">
          <button role="radio" :aria-checked="hasNumber" @click="hasNumber = true">The game shows a number</button>
          <button role="radio" :aria-checked="!hasNumber" @click="hasNumber = false">There is only a bar</button>
        </div>
        <form class="line" @submit.prevent="search">
          <label v-if="hasNumber">
            <span>The number in the game now</span>
            <input v-model.number="number" class="field" type="number" step="any" required v-focus />
          </label>
          <label>
            <span>Kind of number</span>
            <select v-model="type" class="field">
              <option v-for="candidate in types.slice(hasNumber ? 0 : 1)" :key="candidate.value" :value="candidate.value">
                {{ candidate.label }}
              </option>
            </select>
          </label>
          <button class="primary" :disabled="workshop.busy !== ''">Search</button>
        </form>
        <p v-if="!hasNumber" class="hint">
          Most bars are decimal numbers. Hexolium remembers everything first, then you tell it how the bar changed.
        </p>
      </template>
      <template v-else>
        <p v-if="result.count === 0">
          Nothing is left. {{ result.undoable ? "If the last step was wrong, undo it. Otherwise the" : "The" }} game may store the value differently, for example multiplied or as another kind of number.
        </p>
        <template v-else>
          <p class="count">
            <strong>{{ result.count.toLocaleString("en") }}</strong>
            {{ result.count === 1 ? "place fits" : "places fit" }}
          </p>
          <p v-if="result.count > 1">Go back to the game and change the value. Then say what it is now.</p>
          <form v-if="hasNumber" class="line" @submit.prevent="search">
            <label>
              <span>The number in the game now</span>
              <input v-model.number="number" class="field" type="number" step="any" required v-focus />
            </label>
            <button class="primary" :disabled="workshop.busy !== ''">Search again</button>
          </form>
          <div class="line">
            <button
              v-for="comparison in comparisons"
              :key="comparison.value"
              class="quiet"
              :disabled="workshop.busy !== ''"
              @click="workshop.nextSearch(comparison.value, 0)"
            >
              {{ comparison.label }}
            </button>
          </div>
        </template>
        <ul v-if="listed.length > 0" class="matches">
          <li v-for="(match, index) in listed" :key="`${match.type}-${match.address}`">
            <span class="value">{{ format(workshop.values[index]) }}</span>
            <span class="grow">{{ typeName(match) }} at {{ match.address.toString(16).toUpperCase() }}</span>
            <button class="quiet" :disabled="workshop.busy !== ''" @click="choose(match, workshop.values[index])">Choose</button>
          </li>
        </ul>
        <div class="links">
          <button v-if="result.undoable" class="link" :disabled="workshop.busy !== ''" @click="workshop.undoSearch()">Undo the last step</button>
          <button class="link" :disabled="workshop.busy !== ''" @click="workshop.resetSearch()">Start over</button>
        </div>
      </template>
    </section>

    <template v-else>
      <section class="panel">
        <h2>2. Is this the right one?</h2>
        <p>
          It is <strong>{{ format(chosenValue) }}</strong> now. Write another number and look at the game. If nothing changes,
          choose another place.
        </p>
        <form class="line" @submit.prevent="write">
          <label>
            <span>New number</span>
            <input v-model.number="trial" class="field" type="number" step="any" required />
          </label>
          <button class="quiet" :disabled="workshop.busy !== ''">Write into the game</button>
          <button type="button" class="quiet" :disabled="workshop.busy !== ''" @click="release">Choose another place</button>
        </form>
      </section>
      <section class="panel">
        <h2>3. Turn it into a cheat</h2>
        <div class="options">
          <div>
            <h3>Set the value</h3>
            <p>Players choose the number. Good for health, money and ammunition.</p>
            <button class="primary" :disabled="workshop.busy !== ''" @click="keepValue">Create value cheat</button>
          </div>
          <div>
            <h3>Stop the game from changing it</h3>
            <p>
              Hexolium watches the value for ten seconds. Change it in the game during that time, for example by taking
              damage.
            </p>
            <button class="quiet" :disabled="workshop.busy !== ''" @click="watchValue">Watch the value</button>
          </div>
        </div>
        <p v-if="pathless" class="warned">
          No lasting way leads to this value. Try to stop the game from changing it instead, or choose another place.
        </p>
        <p v-if="writers?.length === 0" class="warned">
          Nothing changed the value during these ten seconds. Start again and change it in the game right away.
        </p>
        <template v-else-if="writers">
          <p class="found">
            These instructions changed the value. Switching one off can also affect enemies, so try the cheat afterwards.
          </p>
          <ul class="matches">
            <li v-for="(writer, index) in writers" :key="index">
              <span class="grow">
                <code>{{ writer.code || "Unknown instruction" }}</code>
                <small>{{ writer.count === 1 ? "Changed it once" : `Changed it ${writer.count} times` }}</small>
              </span>
              <button v-if="writer.entry" class="quiet" @click="emit('create', writer.entry)">Switch this off</button>
              <span v-else class="hint">Cannot be switched off safely</span>
            </li>
          </ul>
        </template>
      </section>
    </template>
    <p v-if="workshop.busy" class="busy" role="status">{{ workshop.busy }}</p>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

@keyframes run {
  to {
    background-position: -200% 100%;
  }
}

.links {
  display: flex;
  gap: 22px;
}

.finder {
  display: grid;
  gap: 14px;
}

.panel {
  @include panel;

  display: grid;
  justify-items: start;
  gap: 16px;

  > p {
    max-width: 68ch;
  }
}

h2 {
  font-size: 21px;
  font-stretch: 118%;
  font-weight: 750;
}

h3 {
  font-size: 17px;
  font-weight: 680;
}

.tabs {
  display: flex;
  gap: 6px;

  button {
    padding: 8px 16px;
    border-radius: 4px;
    background: rgba(#000, 0.4);
    font-weight: 600;

    &[aria-checked="true"] {
      @include ring($neon);

      background: rgba($green, 0.12);
    }
  }
}

.line {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  gap: 10px;
}

label {
  display: grid;
  gap: 5px;
  min-width: 210px;
  font-size: 14px;

  span {
    color: $muted;
  }
}

.count strong {
  margin-right: 6px;
  background: $neon;
  background-clip: text;
  color: transparent;
  font-size: 34px;
  font-stretch: 122%;
  font-weight: 820;
  line-height: 1;
}

.matches {
  width: 100%;

  li {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 8px 0;
    border-bottom: 1px solid $line;
  }
}

.value {
  min-width: 100px;
  font-size: 17px;
  font-variant-numeric: tabular-nums;
  font-weight: 700;
}

.grow {
  flex: 1;
  min-width: 0;
  color: $muted;
}

code {
  color: $text;
  font-size: 14px;
  user-select: text;
}

small {
  display: block;
}

.hint {
  color: $muted;
}

.warned {
  @include warning;
}

.link {
  color: $muted;
  text-decoration: underline;

  &:hover:enabled {
    color: $text;
  }
}

.options {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(280px, 1fr));
  gap: 28px;
  width: 100%;

  div {
    display: grid;
    align-content: start;
    justify-items: start;
    gap: 8px;
  }

  p {
    min-height: 3em;
    color: $muted;
  }
}

.busy {
  padding-bottom: 10px;
  background: linear-gradient(90deg, $lime, $green, $cyan, $green, $lime) 0 100% / 200% 3px no-repeat;
  background-repeat: repeat-x;
  font-weight: 650;
  animation: run 2s linear infinite;
}
</style>
