<script setup lang="ts">
import { computed, ref } from "vue";
import HexSwitch from "./HexSwitch.vue";
import type { Preferences } from "../useTrainer";
import { UpdatePhase, type UpdateState } from "../useUpdate";

const props = defineProps<{ preferences: Preferences; update: UpdateState | null }>();
const emit = defineEmits<{ check: []; preview: [preferences: Preferences]; save: [preferences: Preferences] }>();

const warning = ref<HTMLDialogElement | null>(null);

const updateStatus = computed(() => {
  switch (props.update?.phase) {
    case UpdatePhase.Checking:
      return "Checking for a new version.";
    case UpdatePhase.Current:
      return `Version ${props.update.version} is the newest version.`;
    case UpdatePhase.Available:
    case UpdatePhase.Downloading:
    case UpdatePhase.Restarting:
      return `Version ${props.update.available} is available. You use version ${props.update.version}.`;
    case UpdatePhase.Unavailable:
      return "You use a development version. It does not receive updates.";
    default:
      return `You use version ${props.update?.version}.`;
  }
});

const canCheck = computed(() => props.update?.phase === UpdatePhase.Idle || props.update?.phase === UpdatePhase.Current);

function toggleUnverified() {
  if (props.preferences.unverified) {
    emit("save", { ...props.preferences, unverified: false });
  } else {
    warning.value?.showModal();
  }
}

function allowUnverified() {
  warning.value?.close();
  emit("save", { ...props.preferences, unverified: true });
}

function withIntensity(event: Event): Preferences {
  return { ...props.preferences, smokeIntensity: Number((event.target as HTMLInputElement).value) };
}
</script>

<template>
  <div class="settings">
    <h1>Settings</h1>
    <h2>Safety</h2>
    <ul>
      <li class="setting">
        <HexSwitch label="Unverified cheats" :active="preferences.unverified" :disabled="false" @toggle="toggleUnverified" />
        <div class="description">
          <h3>Unverified cheats</h3>
          <p>Also shows cheats and updates that no moderator has checked yet.</p>
        </div>
      </li>
    </ul>
    <h2>Appearance</h2>
    <ul>
      <li class="setting">
        <HexSwitch
          label="Smoke"
          :active="preferences.smoke"
          :disabled="false"
          @toggle="emit('save', { ...preferences, smoke: !preferences.smoke })"
        />
        <div class="description">
          <h3>Smoke</h3>
          <p>Shows moving neon smoke in the background. Turn it off to use less graphics power.</p>
        </div>
        <label class="intensity" :class="{ disabled: !preferences.smoke }">
          <span>Intensity {{ preferences.smokeIntensity }}%</span>
          <input
            type="range"
            min="25"
            max="150"
            step="5"
            :value="preferences.smokeIntensity"
            :disabled="!preferences.smoke"
            @input="emit('preview', withIntensity($event))"
            @change="emit('save', withIntensity($event))"
          />
        </label>
      </li>
      <li class="setting">
        <HexSwitch
          label="Moving light"
          :active="preferences.movingLight"
          :disabled="false"
          @toggle="emit('save', { ...preferences, movingLight: !preferences.movingLight })"
        />
        <div class="description">
          <h3>Moving light</h3>
          <p>Lets light run around the border of active cheats.</p>
        </div>
      </li>
    </ul>
    <h2>Updates</h2>
    <ul>
      <li class="setting">
        <HexSwitch
          label="Look for updates"
          :active="preferences.updates"
          :disabled="update?.phase === UpdatePhase.Unavailable"
          @toggle="emit('save', { ...preferences, updates: !preferences.updates })"
        />
        <div class="description">
          <h3>Look for updates</h3>
          <p>Asks GitHub for new versions while Hexolium is open. Nothing is installed without you.</p>
          <p role="status">{{ updateStatus }}</p>
        </div>
        <button v-if="canCheck" class="check" @click="emit('check')">Check now</button>
      </li>
    </ul>
    <p class="slogan">Power to the players. Credit to the creators.</p>
    <dialog ref="warning" aria-labelledby="warning-title">
      <div class="warning">
        <h2 id="warning-title" class="caution">Allow unverified cheats?</h2>
        <p>
          Cheats change the memory and program code of your game. Nobody has checked unverified cheats, so they can crash
          the game, damage save files or, in the worst case, run harmful code on your computer.
        </p>
        <p>Only use them if you trust the creator. Verified cheats carry a check mark.</p>
        <div class="actions">
          <button autofocus @click="warning?.close()">Keep them hidden</button>
          <button class="risky" @click="allowUnverified">Allow unverified cheats</button>
        </div>
      </div>
    </dialog>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.settings {
  position: relative;
  padding: 44px $gutter $gutter;
}

h1 {
  margin-bottom: 36px;
  font-size: 40px;
  font-stretch: 125%;
  font-weight: 820;
  letter-spacing: -0.015em;
  line-height: 1;
}

h2 {
  padding-bottom: 12px;
  font-size: 19px;
  font-stretch: 118%;
  font-weight: 700;
}

ul {
  display: grid;
  gap: 10px;
}

ul + h2 {
  margin-top: 32px;
}

dialog {
  @include chamfer(18px);

  max-width: 540px;
  padding: 2px;
  border: 0;
  background: $warning;
  color: $text;

  &::backdrop {
    background: rgba(#000, 0.75);
  }
}

.warning {
  @include chamfer(17.4px);
  @include carbon-weave;

  display: grid;
  gap: 14px;
  padding: 30px;

  h2 {
    padding: 0;
    font-size: 23px;
  }
}

.actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
  margin-top: 8px;

  button {
    padding: 10px 18px;
    border: 1px solid #46545a;
    border-radius: 4px;
    font-weight: 700;

    &:hover {
      background: rgba(#fff, 0.07);
    }
  }

  .caution {
    @include warning;
  }

  .risky {
    border-color: $warning;
    color: $warning;
  }
}

.setting {
  @include chamfer(16px);
  @include carbon-weave;

  display: flex;
  align-items: center;
  gap: 20px;
  min-height: 88px;
  padding: 14px 24px 14px 20px;
}

.description {
  flex: 1;
  min-width: 0;

  p {
    max-width: 60ch;
    color: $muted;
    font-size: 14px;
  }
}

h3 {
  font-size: 17px;
  font-stretch: 106%;
  font-weight: 680;
}

.slogan {
  width: fit-content;
  margin-top: 40px;
  background: $neon;
  background-clip: text;
  color: transparent;
  font-stretch: 118%;
  font-weight: 700;
}

.check {
  @include quiet-button;

  flex: none;
}

.intensity {
  display: grid;
  gap: 8px;
  flex: none;
  width: 190px;
  font-size: 14px;
  font-variant-numeric: tabular-nums;

  &.disabled {
    opacity: 0.4;
  }
}

@media (max-width: 1000px) {
  .setting {
    flex-wrap: wrap;
    justify-content: flex-end;
  }

  .description {
    flex-basis: calc(100% - 84px);
  }
}

input {
  width: 100%;
  height: 18px;
  margin: 0;
  background: $neon center / 100% 4px no-repeat;
  appearance: none;

  &::-webkit-slider-thumb {
    width: 20px;
    height: 17px;
    clip-path: $hexagon;
    background: $text;
    appearance: none;
  }
}
</style>
