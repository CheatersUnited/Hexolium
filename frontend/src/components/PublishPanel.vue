<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import type { AccountModel } from "../useAccount";
import { Check, type WorkshopModel } from "../useWorkshop";
import SignIn from "./SignIn.vue";

const props = defineProps<{ workshop: WorkshopModel; account: AccountModel }>();
defineEmits<{ done: [] }>();
const notes = ref("");
const published = ref(false);
const publishing = ref(false);

const cheats = computed(() => props.workshop.state?.cheats ?? []);
const unchecked = computed(() => cheats.value.filter((cheat) => cheat.check !== Check.CheckPassed).map((cheat) => cheat.entry.name));

const official = computed(() => {
  const profile = props.account.state?.profile;
  return Boolean(profile?.publisher) && profile?.publisher !== profile?.name;
});

async function publish() {
  publishing.value = true;
  published.value = await props.account.publish(notes.value);
  publishing.value = false;
}

onMounted(() => props.account.load());
</script>

<template>
  <section class="panel">
    <template v-if="published">
      <h2>Published</h2>
      <p>
        Players who allow unverified cheats can use them now. Once a moderator has checked them, they get the check mark and
        everyone sees them.
      </p>
      <button class="primary" @click="$emit('done')">Done</button>
    </template>
    <template v-else>
      <h2>Publish {{ cheats.length === 1 ? "1 cheat" : `${cheats.length} cheats` }}</h2>
      <p v-if="unchecked.length > 0" class="warned">
        Not proven after a restart yet: {{ unchecked.join(", ") }}. Restart the game and check them first, otherwise they may
        only work on your computer.
      </p>
      <p v-if="!workshop.state?.tested" class="warned">
        Start the game and make sure every cheat is ready, so that Hexolium can note the tested version.
      </p>
      <p v-if="!account.state">Loading your account.</p>
      <p v-else-if="!account.state.available">This version of Hexolium is not connected to a server, so you cannot publish.</p>
      <SignIn v-else-if="!account.state.signedIn" :account="account" />
      <form v-else @submit.prevent="publish">
        <p v-if="official">
          They appear as {{ account.state.profile?.publisher }}. All cheats that {{ account.state.profile?.publisher }} has
          published for this game are replaced, including those from other official users.
        </p>
        <p v-else>They appear under your name {{ account.state.profile?.name }}. An earlier version of yours is replaced.</p>
        <label>
          <span>What is new? Optional</span>
          <textarea v-model="notes" class="field" rows="3" maxlength="2000" />
        </label>
        <button class="primary" :disabled="publishing || !workshop.state?.tested">Publish</button>
      </form>
    </template>
  </section>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.panel,
form {
  display: grid;
  justify-items: start;
  gap: 16px;
}

.panel {
  @include panel;
}

form {
  width: 100%;
}

h2 {
  font-size: 21px;
  font-stretch: 118%;
  font-weight: 750;
}

p {
  max-width: 68ch;
}

label {
  display: grid;
  gap: 5px;
  width: 100%;
  font-size: 14px;

  span {
    color: $muted;
  }
}

textarea {
  resize: vertical;
}

.warned {
  @include warning;
}
</style>
