<script setup lang="ts">
defineProps<{ src: string | null }>()
</script>

<template>
  <!-- Decorative: the game name follows. Hidden if the remote picture fails to load. -->
  <img
    v-if="src"
    class="game-icon"
    :src="src"
    alt=""
    width="16"
    height="16"
    loading="lazy"
    referrerpolicy="no-referrer"
    @error="($event.target as HTMLImageElement).hidden = true"
  />
</template>
