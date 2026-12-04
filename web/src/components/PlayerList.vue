<script setup lang="ts">
import type { Player } from '../api'
import { useI18n } from 'vue-i18n'
import { textOn } from '../colors'
import ColorDot from './ColorDot.vue'

defineProps<{ players: Player[] }>()
const { t } = useI18n()
</script>

<template>
  <ul class="player-list">
    <li v-for="p in players" :key="p.id" :class="{ muted: p.archived }">
      <!-- Winners: a trophy instead of the dot, and the name highlighted in their colour. -->
      <template v-if="p.won">
        <span class="winner-icon" aria-hidden="true">🏆</span>
        <mark class="winner" :title="t('sessions.winner')" :style="p.color ? { background: p.color, color: textOn(p.color) } : undefined">
          {{ p.name }}
        </mark>
        <span class="visually-hidden"> ({{ t('sessions.winner') }})</span>
      </template>
      <template v-else><ColorDot :color="p.color" />{{ p.name }}</template>
    </li>
  </ul>
</template>
