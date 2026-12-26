import { computed, onUnmounted, ref, watch } from "vue";
import * as Service from "../bindings/github.com/CheatersUnited/Hexolium/internal/desktop/service";
import { Phase } from "./useTrainer";

export type Stage = "starting" | "connecting" | "ready";

export interface Launch {
  stage: Stage | null;
  overdue: boolean;
}

export const overdueText = "The game has not started yet. Look at Steam, it may be updating the game or showing a message.";

const patience = 90_000;
const readyDuration = 1100;

export function useLaunch(attempt: (action: () => Promise<unknown>) => Promise<void>, phaseOf: (appId: number) => string | undefined) {
  const appId = ref(0);
  const ready = ref(false);
  const overdueAppId = ref(0);
  let timer = 0;

  const phase = computed(() => (appId.value ? phaseOf(appId.value) : undefined));
  const stage = computed<Stage>(() => {
    if (ready.value) {
      return "ready";
    }

    return phase.value === Phase.Connecting ? "connecting" : "starting";
  });

  function stop() {
    window.clearTimeout(timer);
    appId.value = 0;
    ready.value = false;
  }

  function wait() {
    window.clearTimeout(timer);
    timer = window.setTimeout(() => {
      overdueAppId.value = appId.value;
      stop();
    }, patience);
  }

  async function start(next: number) {
    stop();
    overdueAppId.value = 0;
    appId.value = next;
    wait();
    await attempt(async () => {
      try {
        await Service.Launch(next);
      } catch (error) {
        stop();
        throw error;
      }
    });
  }

  watch(phase, (next) => {
    if (next === Phase.Connected) {
      ready.value = true;
      window.clearTimeout(timer);
      timer = window.setTimeout(stop, readyDuration);
    } else if (next === Phase.Failed) {
      stop();
    }
  });
  onUnmounted(stop);

  return {
    start,
    stop,
    running: computed(() => appId.value > 0),
    of: (game: number): Launch => ({
      stage: game > 0 && game === appId.value ? stage.value : null,
      overdue: game > 0 && game === overdueAppId.value,
    }),
  };
}
