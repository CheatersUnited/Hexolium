import { onMounted, onUnmounted, ref } from "vue";

export function useResting() {
  const resting = ref(false);
  const update = () => (resting.value = document.hidden || !document.hasFocus());
  const rest = () => (resting.value = true);

  onMounted(() => {
    window.addEventListener("focus", update);
    window.addEventListener("blur", rest);
    document.addEventListener("visibilitychange", update);
  });
  onUnmounted(() => {
    window.removeEventListener("focus", update);
    window.removeEventListener("blur", rest);
    document.removeEventListener("visibilitychange", update);
  });

  return resting;
}
