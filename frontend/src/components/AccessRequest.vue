<script setup lang="ts">
defineEmits<{ allow: [] }>();
</script>

<template>
  <div class="request">
    <p>
      Linux protects the memory of running games. Allow Hexolium to access your Steam games. Your system asks for the
      administrator password, and only a small helper program receives the permission.
    </p>
    <button class="primary" @click="$emit('allow')">Allow access</button>
  </div>
</template>

<style scoped lang="scss">
@use "../styles/tokens" as *;

.request {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 14px 22px;
}

p {
  @include warning;

  flex: 1 1 340px;
  max-width: 62ch;
}
</style>
