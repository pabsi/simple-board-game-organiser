<script setup lang="ts">
import type { Player } from '../api'
import ColorDot from './ColorDot.vue'

defineProps<{ players: Player[] }>()
</script>

<template>
  <ul class="player-list">
    <li v-for="p in players" :key="p.id" :class="{ muted: p.archived }"><ColorDot :color="p.color" />{{ p.name }}</li>
  </ul>
</template>
