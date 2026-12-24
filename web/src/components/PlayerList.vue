<script setup lang="ts">
import type { Player } from '../api'
import { useI18n } from 'vue-i18n'
import { textOn } from '../colors'

defineProps<{ players: Player[] }>()
const { t } = useI18n()
</script>

<template>
  <ul class="player-list">
    <!-- Every name is highlighted in the player's colour; winners also get a trophy. -->
    <li v-for="p in players" :key="p.id" :class="{ muted: p.archived }">
      <mark
        :title="p.won ? t('sessions.winner') : undefined"
        :style="p.color ? { background: p.color, color: textOn(p.color) } : undefined"
      >
        <span v-if="p.won" aria-hidden="true">🏆 </span>{{ p.name }}
      </mark>
      <span v-if="p.won" class="visually-hidden"> ({{ t('sessions.winner') }})</span>
    </li>
  </ul>
</template>
