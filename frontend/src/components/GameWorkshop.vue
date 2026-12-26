<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { AccountModel } from "../useAccount";
import { Check, emptyEntry, Kind, Phase, type Cheat, type Entry, type WorkshopModel } from "../useWorkshop";
import AccessRequest from "./AccessRequest.vue";
import CheatEnginePanel from "./CheatEnginePanel.vue";
import CheatForm from "./CheatForm.vue";
import { overdueText, type Launch } from "../useLaunch";
import HexSwitch from "./HexSwitch.vue";
import LaunchProgress from "./LaunchProgress.vue";
import PublishPanel from "./PublishPanel.vue";
import ValueFinder from "./ValueFinder.vue";

type View = "list" | "finder" | "cheat-engine" | "form" | "publish";

const props = defineProps<{ workshop: WorkshopModel; account: AccountModel; launch: Launch }>();
defineEmits<{ launch: [appId: number]; cancel: []; allow: [] }>();
const view = ref<View>("list");
const edited = ref<Entry | null>(null);
const shown = ref<Record<string, number | "">>({});
const doomed = ref<Cheat | null>(null);
const deletion = ref<HTMLDialogElement | null>(null);
const combined = ref<Cheat | null>(null);
const combination = ref<HTMLDialogElement | null>(null);
const gameName = ref("");

const state = computed(() => props.workshop.state!);
const cheats = computed(() => state.value.cheats);

const isOverdue = computed(() => props.launch.overdue && state.value.phase === Phase.Waiting && state.value.programs.length < 2);

const status = computed(() => {
  switch (state.value.phase) {
    case Phase.Connected:
      return state.value.problem || "Connected";
    case Phase.Connecting:
      return "Connecting to the game";
    case Phase.Failed:
      return `Could not connect: ${state.value.problem}`;
    default:
      if (isOverdue.value) {
        return overdueText;
      }

      return state.value.programs.length > 1
        ? "Which of these programs is the game?"
        : "Start the game. Hexolium connects on its own.";
  }
});

watch(
  () => state.value.game.name,
  (name) => (gameName.value = name),
  { immediate: true },
);

function edit(entry: Entry) {
  edited.value = JSON.parse(JSON.stringify(entry));
  view.value = "form";
}

async function save(entry: Entry) {
  if (await props.workshop.save(entry)) {
    view.value = "list";
  }
}

function confirm(cheat: Cheat) {
  const number = shown.value[cheat.entry.id];
  if (typeof number === "number") {
    props.workshop.confirm(cheat, number);
  }
}

function askDeletion(cheat: Cheat) {
  doomed.value = cheat;
  deletion.value?.showModal();
}

function remove() {
  deletion.value?.close();
  if (doomed.value) {
    props.workshop.remove(doomed.value);
  }
}

const partners = computed(() => cheats.value.filter((cheat) => cheat.entry.id !== combined.value?.entry.id));

function askCombination(cheat: Cheat) {
  combined.value = cheat;
  combination.value?.showModal();
}

function combine(added: Cheat) {
  combination.value?.close();
  if (combined.value) {
    props.workshop.combine(combined.value, added);
  }
}

function describe(cheat: Cheat): string {
  if (!props.workshop.connected) {
    return cheat.entry.description;
  }

  if (cheat.problem) {
    return cheat.problem;
  }

  return cheat.value === null ? "Ready" : `Now ${Number(cheat.value.toFixed(3))} in the game`;
}
</script>

<template>
  <div class="editor">
    <header>
      <button class="back" @click="view === 'list' ? workshop.close() : (view = 'list')">
        {{ view === "list" ? "Back to all games" : "Back to the cheats" }}
      </button>
      <h1>{{ state.game.name }}</h1>
      <LaunchProgress v-if="launch.stage" class="state" :stage="launch.stage" @cancel="$emit('cancel')" />
      <AccessRequest v-else-if="state.protected" class="state" @allow="$emit('allow')" />
      <div v-else class="state">
        <p :class="{ connected: workshop.connected && !state.problem, failed: state.phase === Phase.Failed || state.problem || isOverdue }">
          {{ status }}
        </p>
        <button v-if="state.phase === Phase.Waiting && state.game.appId > 0 && state.programs.length < 2" class="primary" @click="$emit('launch', state.game.appId)">
          Play
        </button>
        <button v-if="state.phase === Phase.Failed" class="quiet" @click="workshop.retry()">Try again</button>
      </div>
      <div v-if="state.programs.length > 1" class="programs">
        <button v-for="program in state.programs" :key="program" class="quiet" @click="workshop.selectProgram(program)">
          {{ program }}
        </button>
      </div>
    </header>

    <ValueFinder v-if="view === 'finder'" :workshop="workshop" @create="edit" />
    <CheatEnginePanel v-else-if="view === 'cheat-engine'" :workshop="workshop" @create="edit" @done="view = 'list'" />
    <CheatForm v-else-if="view === 'form' && edited" :entry="edited" :busy="workshop.busy !== ''" @save="save" @cancel="view = 'list'" />
    <PublishPanel v-else-if="view === 'publish'" :workshop="workshop" :account="account" @done="view = 'list'" />
    <template v-else>
      <ul v-if="cheats.length > 0" class="cheats">
        <li v-for="cheat in cheats" :key="cheat.entry.id">
          <div class="row">
            <HexSwitch
              :label="`Try ${cheat.entry.name}`"
              :active="cheat.active"
              :disabled="!workshop.connected || !cheat.available"
              @toggle="workshop.setActive(cheat, !cheat.active)"
            />
            <div class="text">
              <h2>{{ cheat.entry.name }}</h2>
              <p :class="{ failed: workshop.connected && cheat.problem }">{{ describe(cheat) }}</p>
            </div>
            <button class="quiet" @click="edit(cheat.entry)">Edit</button>
            <button v-if="cheats.length > 1" class="quiet" @click="askCombination(cheat)">Combine</button>
            <button class="quiet" @click="askDeletion(cheat)">Delete</button>
          </div>
          <p v-if="cheat.entry.additional.length > 0" class="later">
            Also changes {{ cheat.entry.additional.map((part) => part.name).join(", ") }}.
            <button class="link" @click="workshop.separate(cheat)">Separate them</button>
          </p>
          <form
            v-if="workshop.connected && cheat.check === Check.CheckNow && cheat.entry.kind === Kind.ValueKind"
            class="check"
            @submit.prevent="confirm(cheat)"
          >
            <label>
              <span>
                You have restarted the game. Load your save, then enter the number the game shows for this value now.
                Hexolium drops every way that leads somewhere else.
              </span>
              <input v-model.number="shown[cheat.entry.id]" class="field number" type="number" step="any" required />
            </label>
            <button class="primary" :disabled="workshop.busy !== ''">Check</button>
          </form>
          <p v-else-if="workshop.connected && cheat.check === Check.CheckLater" class="later">
            Restart the game once to find out whether this cheat still works then.
          </p>
        </li>
      </ul>
      <p v-else class="nothing">
        No cheats yet. Look for a value such as health or money, or enter a code location if you already know it.
      </p>
      <div class="actions">
        <button class="primary" :disabled="!workshop.connected" @click="view = 'finder'">Find a value</button>
        <button class="quiet" :disabled="!state.game.executable" @click="view = 'cheat-engine'">Use Cheat Engine</button>
        <button class="quiet" :disabled="!state.game.executable" @click="edit(emptyEntry(Kind.ValueKind))">Enter a value by hand</button>
        <button class="quiet" :disabled="!state.game.executable" @click="edit(emptyEntry(Kind.PatchKind))">Enter a code change by hand</button>
        <button v-if="cheats.length > 0" class="quiet" @click="view = 'publish'">Publish</button>
      </div>
      <form v-if="state.game.appId === 0 && state.game.executable" class="name" @submit.prevent="workshop.renameGame(gameName)">
        <label>
          <span>Name of the game</span>
          <input v-model="gameName" class="field" required />
        </label>
        <button class="quiet" :disabled="gameName === state.game.name">Rename</button>
      </form>
    </template>
    <p v-if="workshop.busy && view !== 'finder'" class="busy" role="status">{{ workshop.busy }}</p>

    <dialog ref="combination" class="dialog" aria-labelledby="combination-title">
      <h2 id="combination-title">Combine {{ combined?.entry.name }} with</h2>
      <p>Both work with one switch afterwards. Players can only change the number of {{ combined?.entry.name }}.</p>
      <div class="partners">
        <button v-for="partner in partners" :key="partner.entry.id" class="quiet" @click="combine(partner)">{{ partner.entry.name }}</button>
      </div>
      <div class="actions">
        <button class="quiet" autofocus @click="combination?.close()">Cancel</button>
      </div>
    </dialog>

    <dialog ref="deletion" class="dialog" aria-labelledby="deletion-title">
      <h2 id="deletion-title">Delete {{ doomed?.entry.name }}?</h2>
      <p>The cheat is removed from your computer. A published version stays online until you publish again.</p>
      <div class="actions">
        <button class="quiet" autofocus @click="deletion?.close()">Keep cheat</button>
        <button class="quiet risky" @click="remove">Delete cheat</button>
      </div>
    </dialog>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.editor {
  position: relative;
  display: grid;
  gap: 24px;
  padding: 30px $gutter $gutter;
}

h1 {
  @include page-title;

  margin-top: 14px;
  text-wrap: balance;
}

.back {
  color: $muted;
  font-weight: 600;

  &:hover {
    color: $text;
  }
}

.state,
.programs,
.actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
}

.state {
  min-height: 42px;
  margin-top: 10px;
}

.programs {
  margin-top: 10px;
}

.connected {
  background: $neon;
  background-clip: text;
  color: transparent;
  font-weight: 700;
}

.failed {
  @include warning;

  color: $warning !important;
}

.cheats {
  display: grid;
  gap: 10px;

  li {
    @include chamfer(16px);
    @include carbon-weave;

    padding: 14px 24px 14px 20px;
  }
}

.row {
  display: flex;
  align-items: center;
  gap: 14px;
}

.text {
  flex: 1;
  min-width: 0;
  margin-left: 6px;

  h2 {
    font-size: 17px;
    font-stretch: 106%;
    font-weight: 680;
  }

  p {
    color: $muted;
    font-size: 14px;
    font-variant-numeric: tabular-nums;

    &::first-letter {
      text-transform: uppercase;
    }
  }
}

.check {
  display: flex;
  align-items: flex-end;
  gap: 14px;
  margin-top: 14px;
  padding-top: 14px;
  border-top: 1px solid $line;

  label {
    display: grid;
    flex: 1;
    gap: 10px;
  }
}

.number {
  max-width: 200px;
}

.later {
  margin: 8px 0 0 84px;
  color: $muted;
  font-size: 14px;
}

.link {
  color: $text;
  font-weight: 600;
  text-decoration: underline;
}

.partners {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.nothing {
  @include panel;

  font-size: 16px;
}

.name {
  display: flex;
  align-items: flex-end;
  gap: 10px;
  max-width: 480px;

  label {
    display: grid;
    flex: 1;
    gap: 5px;
    font-size: 14px;
  }

  span {
    color: $muted;
  }
}

.busy {
  color: $green;
  font-weight: 650;
}
</style>
