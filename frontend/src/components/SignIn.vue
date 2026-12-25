<script setup lang="ts">
import type { AccountModel } from "../useAccount";

defineProps<{ account: AccountModel }>();
</script>

<template>
  <div class="sign-in">
    <template v-if="account.waiting">
      <p>Continue in your browser. Hexolium waits until you are signed in.</p>
      <button class="quiet" @click="account.cancelSignIn()">Cancel</button>
    </template>
    <template v-else>
      <p>Sign in to publish your cheats. Hexolium only uses your name there and never asks for your email address.</p>
      <div class="providers">
        <button v-for="provider in account.providers" :key="provider.id" class="primary" @click="account.signIn(provider.id)">
          Sign in with {{ provider.name }}
        </button>
      </div>
      <p v-if="account.providers.length === 0">Signing in is not available right now.</p>
    </template>
  </div>
</template>

<style scoped lang="scss">
.sign-in {
  display: grid;
  justify-items: start;
  gap: 16px;
}

p {
  max-width: 62ch;
}

.providers {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
}
</style>
