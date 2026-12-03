<script setup lang="ts">
defineProps<{ color: string | null }>()
</script>

<template>
  <span class="color-dot" :style="{ background: color ?? 'var(--pico-muted-color)' }" aria-hidden="true"></span>
</template>
