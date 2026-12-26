import { onMounted, onUnmounted, ref } from "vue";
import { Events } from "@wailsio/runtime";
import * as Service from "../bindings/github.com/CheatersUnited/Hexolium/internal/update/service";
import { Phase as UpdatePhase, type State as UpdateState } from "../bindings/github.com/CheatersUnited/Hexolium/internal/update/models";

export { UpdatePhase };
export type { UpdateState };

export function useUpdate(attempt: (action: () => Promise<unknown>) => Promise<void>) {
  const state = ref<UpdateState | null>(null);
  const progress = ref(0);

  function apply(next: UpdateState) {
    if (next.phase === UpdatePhase.Downloading && state.value?.phase !== UpdatePhase.Downloading) {
      progress.value = 0;
    }

    state.value = next;
  }

  const unsubscribe = [
    Events.On("update", (event) => apply(event.data)),
    Events.On("wails:updater:download-progress", (event: { data: { written: number; total: number } }) => {
      progress.value = event.data.total > 0 ? event.data.written / event.data.total : 0;
    }),
  ];

  onMounted(() => attempt(async () => apply(await Service.State())));
  onUnmounted(() => unsubscribe.forEach((stop) => stop()));

  return {
    state,
    progress,
    check: () => attempt(() => Service.Check()),
    install: () => attempt(() => Service.Install()),
  };
}
