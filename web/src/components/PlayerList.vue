<script setup lang="ts">
import type { Player } from '../api'
import { useI18n } from 'vue-i18n'
import ColorDot from './ColorDot.vue'

defineProps<{ players: Player[] }>()
const { t } = useI18n()
</script>

<template>
  <ul class="player-list">
    <li v-for="p in players" :key="p.id" :class="{ muted: p.archived }">
      <ColorDot :color="p.color" />{{ p.name }}<span v-if="p.won" class="winner" :title="t('sessions.winner')"> 🏆<span class="visually-hidden">{{ t('sessions.winner') }}</span></span>
    </li>
  </ul>
</template>
