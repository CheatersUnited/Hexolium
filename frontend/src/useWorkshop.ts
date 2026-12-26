import { computed, onMounted, onUnmounted, reactive, ref } from "vue";
import { Events } from "@wailsio/runtime";
import * as Workshop from "../bindings/github.com/CheatersUnited/Hexolium/internal/workshop/workshop";
import {
  Check,
  Kind,
  Phase,
  type Cheat,
  type Draft,
  type Entry,
  type ImportResult,
  type State,
  type Table,
  type Writer,
} from "../bindings/github.com/CheatersUnited/Hexolium/internal/workshop/models";
import { Mode, Resolution, ValueType } from "../bindings/github.com/CheatersUnited/Hexolium/catalyst/definition/models";
import { Comparison, type Match } from "../bindings/github.com/CheatersUnited/Hexolium/catalyst/search/models";
import type { SearchResult } from "../bindings/github.com/CheatersUnited/Hexolium/internal/protocol/models";

export type { Cheat, Draft, Entry, ImportResult, Match, SearchResult, Table, Writer };
export { Check, Comparison, Kind, Mode, Phase, Resolution, ValueType };
export type Attempt = (action: () => Promise<unknown>) => Promise<void>;
export type WorkshopModel = ReturnType<typeof useWorkshop>;

export function emptyEntry(kind: Kind): Entry {
  return {
    id: "",
    name: "",
    description: "",
    category: "",
    kind,
    module: "",
    signature: "",
    hash: "",
    offset: 0,
    resolution: Resolution.Direct,
    trailingBytes: 0,
    pointers: [],
    type: ValueType.Int32,
    mode: Mode.Freeze,
    default: 0,
    minimum: null,
    maximum: null,
    original: "",
    replacement: "",
    additional: [],
  };
}

export function useWorkshop(attempt: Attempt) {
  const state = ref<State | null>(null);
  const drafts = ref<Draft[]>([]);
  const programs = ref<string[]>([]);
  const busy = ref("");
  const result = ref<SearchResult | null>(null);
  const values = ref<(number | null)[]>([]);

  const connected = computed(() => state.value?.phase === Phase.Connected);
  const isOpen = computed(() => state.value !== null && state.value.phase !== Phase.Closed);

  async function work(description: string, action: () => Promise<unknown>) {
    if (busy.value) {
      return;
    }

    busy.value = description;
    try {
      await attempt(action);
    } finally {
      busy.value = "";
    }
  }

  async function loadDrafts() {
    drafts.value = await Workshop.Drafts();
  }

  function applyResult(next: SearchResult) {
    result.value = next;
    values.value = next.matches.map((match) => match.value);
  }

  function apply(next: State) {
    if (next.phase !== Phase.Connected) {
      result.value = null;
    }

    state.value = next;
  }

  const unsubscribe = Events.On("workshop", (event) => apply(event.data));
  onMounted(() => attempt(async () => apply(await Workshop.State())));
  onUnmounted(() => unsubscribe());

  async function obtain<Result>(description: string, action: () => Promise<Result>): Promise<Result | null> {
    let obtained: Result | null = null;
    await work(description, async () => (obtained = await action()));
    return obtained;
  }

  return reactive({
    state,
    drafts,
    programs,
    busy,
    result,
    values,
    connected,
    isOpen,
    loadDrafts: () => attempt(loadDrafts),
    loadPrograms: () => attempt(async () => (programs.value = await Workshop.RunningPrograms())),
    open: (name: string, appId: number, executable: string) => attempt(() => Workshop.Open(name, appId, executable)),
    selectProgram: (executable: string) => attempt(() => Workshop.SelectProgram(executable)),
    renameGame: (name: string) => attempt(() => Workshop.RenameGame(name)),
    retry: () => attempt(() => Workshop.Retry()),
    close: () =>
      attempt(async () => {
        await Workshop.Close();
        await loadDrafts();
      }),
    startSearch: (type: ValueType, comparison: Comparison, value: number) =>
      work("Searching the memory of the game", async () => applyResult(await Workshop.StartSearch(type, comparison, value, 0))),
    nextSearch: (comparison: Comparison, value: number) =>
      work("Comparing with the last search", async () => applyResult(await Workshop.NextSearch(comparison, value, 0))),
    undoSearch: () => work("Returning to the last step", async () => applyResult(await Workshop.UndoSearch())),
    resetSearch: () => (result.value = null),
    refreshValues: async () => {
      if (!busy.value && connected.value && result.value) {
        const read = await Workshop.ReadMatches(result.value.matches).catch(() => null);
        if (read && read.length === result.value?.matches.length) {
          values.value = read;
        }
      }
    },
    writeMatch: (match: Match, value: number) => attempt(() => Workshop.WriteMatch(match, value)),
    findPaths: async (match: Match) => {
      let entry: Entry | null = null;
      let finished = false;
      await work("Looking for a way that survives a restart", async () => {
        entry = await Workshop.FindPaths(match);
        finished = true;
      });
      return { entry: entry as Entry | null, finished };
    },
    findWriters: async (match: Match) => {
      let writers: Writer[] | null = null;
      await work("Watching the value. Change it in the game now.", async () => (writers = await Workshop.FindWriters(match)));
      return writers as Writer[] | null;
    },
    locateAddress: (address: string, offsets: string, type: ValueType) =>
      obtain("Looking for a way that survives an update", () => Workshop.LocateAddress(address, offsets, type)),
    openTable: () => obtain("Reading the table", () => Workshop.OpenTable()),
    importTable: (positions: number[]) => obtain("Looking up the cheats in the game", () => Workshop.ImportTable(positions)),
    save: async (entry: Entry) => {
      let saved = false;
      await work("Saving", async () => {
        await Workshop.SaveCheat(entry);
        saved = true;
      });
      return saved;
    },
    remove: (cheat: Cheat) => attempt(() => Workshop.DeleteCheat(cheat.entry.id)),
    combine: (cheat: Cheat, added: Cheat) => attempt(() => Workshop.CombineCheats(cheat.entry.id, added.entry.id)),
    separate: (cheat: Cheat) => attempt(() => Workshop.SeparateCheat(cheat.entry.id)),
    setActive: (cheat: Cheat, active: boolean) => attempt(() => Workshop.SetActive(cheat.entry.id, active, null)),
    confirm: (cheat: Cheat, shown: number) => work("Checking the known ways", () => Workshop.ConfirmValue(cheat.entry.id, shown)),
  });
}
