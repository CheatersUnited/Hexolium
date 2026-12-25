import { computed, onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import * as Service from "../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/service";
import type { Cheat, Donation, Game, Pack } from "../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/models";
import { Phase, type Session } from "../bindings/github.com/CheatersUnited/Hexolium/internal/trainer/models";
import type { Preferences } from "../bindings/github.com/CheatersUnited/Hexolium/internal/settings/models";

export type { Cheat, Donation, Game, Pack, Preferences, Session };
export { Phase };

const problemDuration = 6000;

export function isSameGame(left: string, right: string): boolean {
  return left !== "" && left.toLowerCase() === right.toLowerCase();
}

export function useTrainer() {
  const games = ref<Game[]>([]);
  const loaded = ref(false);
  const session = ref<Session | null>(null);
  const selectedKey = ref("");
  const preferences = ref<Preferences | null>(null);
  const problem = ref("");
  let problemTimer = 0;
  let lastExecutable = "";

  const selected = computed(() => games.value.find((game) => game.key === selectedKey.value) ?? null);

  function report(message: string) {
    problem.value = message;
    window.clearTimeout(problemTimer);
    problemTimer = window.setTimeout(() => (problem.value = ""), problemDuration);
  }

  async function attempt(action: () => Promise<unknown>) {
    try {
      await action();
    } catch (error) {
      report(error instanceof Error ? error.message : String(error));
    }
  }

  async function change(action: () => Promise<unknown>) {
    await attempt(async () => {
      try {
        await action();
      } finally {
        await loadGames();
      }
    });
  }

  async function loadGames() {
    games.value = await Service.Games();
    loaded.value = true;
    if (!selected.value) {
      selectedKey.value = games.value[0]?.key ?? "";
    }
  }

  function applySession(next: Session) {
    const started = next.executable !== "" && !isSameGame(next.executable, lastExecutable);
    session.value = next;
    if (started) {
      selectedKey.value = next.executable.toLowerCase();
      lastExecutable = next.executable;
    }
  }

  const unsubscribe = [
    Events.On("session", (event) => applySession(event.data)),
    Events.On("problem", (event) => report(event.data)),
    Events.On("games", () => attempt(loadGames)),
  ];

  onMounted(() =>
    attempt(async () => {
      preferences.value = await Service.Preferences();
      await loadGames();
      applySession(await Service.Session());
    }),
  );
  onUnmounted(() => unsubscribe.forEach((stop) => stop()));

  return {
    games,
    loaded,
    session,
    selected,
    selectedKey,
    problem,
    preferences,
    attempt,
    previewPreferences: (next: Preferences) => (preferences.value = next),
    savePreferences: (next: Preferences) => {
      preferences.value = next;
      return change(() => Service.SetPreferences(next));
    },
    launchApp: (appId: number) => attempt(() => Service.Launch(appId)),
    launch: (game: Game) => attempt(() => Service.Launch(game.appId)),
    setActive: (cheat: Cheat, active: boolean) =>
      attempt(() => (active ? Service.Activate(cheat.id) : Service.Deactivate(cheat.id))),
    setValue: (game: Game, cheat: Cheat, value: number) =>
      change(() => Service.SetValue(game.executable, cheat.id, value)),
    setHotkey: (game: Game, cheat: Cheat, hotkey: string) =>
      change(() => Service.SetHotkey(game.executable, cheat.id, hotkey)),
    selectPack: (game: Game, pack: Pack) => change(() => Service.SelectPack(game.executable, pack.id)),
    setFavoriteCreator: (pack: Pack, favorite: boolean) => change(() => Service.SetFavoriteCreator(pack.creatorId, favorite)),
    setFavoriteGame: (game: Game, favorite: boolean) => change(() => Service.SetFavoriteGame(game.key, favorite)),
    openDonation: (pack: Pack, donation: Donation) => attempt(() => Service.OpenDonation(pack.id, donation.provider)),
  };
}
