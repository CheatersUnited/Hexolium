<script setup lang="ts">
import HexSwitch from "./HexSwitch.vue";
import type { Preferences } from "../useTrainer";

const props = defineProps<{ preferences: Preferences }>();
const emit = defineEmits<{ preview: [preferences: Preferences]; save: [preferences: Preferences] }>();

function withIntensity(event: Event): Preferences {
  return { ...props.preferences, smokeIntensity: Number((event.target as HTMLInputElement).value) };
}
</script>

<template>
  <div class="settings">
    <h1>Settings</h1>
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
