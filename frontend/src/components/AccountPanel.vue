<script setup lang="ts">
import { computed, ref, watch } from "vue";
import type { AccountModel, Publication } from "../useAccount";
import SignIn from "./SignIn.vue";

const props = defineProps<{ account: AccountModel }>();
const name = ref("");
const provider = ref("patreon");
const handle = ref("");
const deleting = ref<HTMLDialogElement | null>(null);
const withdrawing = ref<Publication | null>(null);
const withdrawal = ref<HTMLDialogElement | null>(null);
const dates = new Intl.DateTimeFormat("en", { dateStyle: "medium" });

const profile = computed(() => props.account.state?.profile ?? null);

const statuses: Record<string, string> = {
  approved: "Verified",
  pending: "Published, not verified yet",
  rejected: "Removed by a moderator",
};

watch(
  profile,
  (current) => (name.value = current?.name ?? ""),
  { immediate: true },
);

function providerName(id: string): string {
  return props.account.donationProviders.find((candidate) => candidate.id === id)?.name ?? id;
}

async function addDonation() {
  if (await props.account.setDonation(provider.value, handle.value)) {
    handle.value = "";
  }
}

function askWithdrawal(publication: Publication) {
  withdrawing.value = publication;
  withdrawal.value?.showModal();
}

function withdraw() {
  withdrawal.value?.close();
  if (withdrawing.value) {
    props.account.withdraw(withdrawing.value.packId);
  }
}

function removeAccount() {
  deleting.value?.close();
  props.account.remove();
}
</script>

<template>
  <section>
    <h2>Creator account</h2>
    <div class="panel">
      <p v-if="!account.state">Loading your account.</p>
      <p v-else-if="!account.state.available">
        This version of Hexolium is not connected to a server, so cheats stay on your computer.
      </p>
      <SignIn v-else-if="!account.state.signedIn" :account="account" />
      <template v-else-if="profile">
        <form class="line" @submit.prevent="account.rename(name)">
          <label class="grow">
            <span>Public name</span>
            <input v-model="name" class="field" minlength="3" maxlength="32" pattern="[A-Za-z0-9_\-]+" required />
          </label>
          <button class="quiet" :disabled="name === profile.name">Rename</button>
          <button type="button" class="quiet" @click="account.signOut()">Sign out</button>
        </form>

        <h3>Donation links</h3>
        <ul v-if="profile.donations.length > 0" class="rows">
          <li v-for="link in profile.donations" :key="link.provider">
            <span class="grow"><strong>{{ providerName(link.provider) }}</strong> {{ link.handle }}</span>
            <button class="quiet" @click="account.removeDonation(link.provider)">Remove</button>
          </li>
        </ul>
        <form class="line" @submit.prevent="addDonation">
          <label>
            <span>Service</span>
            <select v-model="provider" class="field">
              <option v-for="candidate in account.donationProviders" :key="candidate.id" :value="candidate.id">
                {{ candidate.name }}
              </option>
            </select>
          </label>
          <label class="grow">
            <span>Your name or link there</span>
            <input v-model="handle" class="field" required />
          </label>
          <button class="quiet">Add link</button>
        </form>

        <template v-if="account.publications.length > 0">
          <h3>Published cheats</h3>
          <ul class="rows">
            <li v-for="publication in account.publications" :key="publication.packId">
              <span class="grow">
                <strong>{{ publication.game }}</strong> version {{ publication.number }}
                <small :class="{ warned: publication.status === 'rejected' }">
                  {{ statuses[publication.status] ?? publication.status }}{{ publication.reason ? `: ${publication.reason}` : "" }}
                </small>
              </span>
              <button class="quiet" @click="askWithdrawal(publication)">Unpublish</button>
            </li>
          </ul>
        </template>

        <h3>Signed in devices</h3>
        <ul class="rows">
          <li v-for="device in account.devices" :key="device.id">
            <span class="grow">
              <strong>{{ device.device }}</strong>
              <small>{{ device.current ? "This device" : `Last used ${dates.format(new Date(device.lastUsedAt))}` }}</small>
            </span>
            <button v-if="!device.current" class="quiet" @click="account.endDevice(device.id)">Sign out</button>
          </li>
        </ul>
        <button class="danger" @click="deleting?.showModal()">Delete account</button>
      </template>
      <template v-else>
        <p>Your account could not be loaded.</p>
        <button class="quiet retry" @click="account.load()">Try again</button>
      </template>
    </div>

    <dialog ref="withdrawal" class="dialog" aria-labelledby="withdrawal-title">
      <h2 id="withdrawal-title">Unpublish these cheats?</h2>
      <p>Players can no longer download your cheats for {{ withdrawing?.game }}. The copy on your computer stays.</p>
      <div class="actions">
        <button class="quiet" autofocus @click="withdrawal?.close()">Keep them published</button>
        <button class="quiet risky" @click="withdraw">Unpublish</button>
      </div>
    </dialog>
    <dialog ref="deleting" class="dialog" aria-labelledby="deleting-title">
      <h2 id="deleting-title">Delete your account?</h2>
      <p>This also removes all cheats and donation links you have published. It cannot be undone.</p>
      <div class="actions">
        <button class="quiet" autofocus @click="deleting?.close()">Keep account</button>
        <button class="quiet risky" @click="removeAccount">Delete account</button>
      </div>
    </dialog>
  </section>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

h2 {
  @include section-title;
}

h3 {
  margin: 28px 0 10px;
  font-size: 16px;
  font-weight: 680;
}

.panel {
  @include panel;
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
  font-size: 14px;

  span {
    color: $muted;
  }
}

.grow {
  flex: 1;
  min-width: 0;
}

.rows {
  display: grid;
  margin-bottom: 14px;

  li {
    display: flex;
    align-items: center;
    gap: 14px;
    padding: 9px 0;
    border-bottom: 1px solid $line;
  }
}

small {
  display: block;
  color: $muted;
  font-size: 13px;

  &.warned {
    @include warning;
  }
}

.retry {
  margin-top: 12px;
}

.danger {
  margin-top: 16px;
  color: $muted;
  font-size: 14px;
  text-decoration: underline;

  &:hover {
    color: $warning;
  }
}
</style>
