<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Score } from '../api'
import ColorDot from '../components/ColorDot.vue'
import GameIcon from '../components/GameIcon.vue'
import { useErrorMessages } from '../errors'
import { rankScores } from '../scoreboard'
import { isAdmin } from '../setup'

const { t, locale } = useI18n()
const { errorMessage } = useErrorMessages()

const scores = ref<Score[]>([])
const loading = ref(true)
const error = ref('')

const ranked = computed(() => rankScores(scores.value))
const percent = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 0 }))

onMounted(async () => {
  try {
    scores.value = await api.getScoreboard()
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h1>{{ t('scoreboard.title') }}</h1>
    </article>
  </header>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <article v-else-if="scores.length === 0">
    <p>{{ t('scoreboard.empty') }}</p>
    <RouterLink v-if="isAdmin" to="/sessions/new" role="button">{{ t('sessions.add') }}</RouterLink>
  </article>
  <template v-else>
    <div class="overflow-auto">
      <table class="striped scoreboard">
        <thead>
          <tr>
            <th scope="col"><span class="wide-only">{{ t('scoreboard.rank') }}</span><span class="narrow-only"><span aria-hidden="true">#</span><span class="visually-hidden">{{ t('scoreboard.rank') }}</span></span></th>
            <th scope="col">{{ t('scoreboard.player') }}</th>
            <th scope="col"><span class="wide-only">{{ t('scoreboard.wins') }}</span><span class="narrow-only"><span aria-hidden="true">🏆</span><span class="visually-hidden">{{ t('scoreboard.wins') }}</span></span></th>
            <th scope="col"><span class="wide-only">{{ t('scoreboard.plays') }}</span><span class="narrow-only"><span aria-hidden="true">🎲</span><span class="visually-hidden">{{ t('scoreboard.plays') }}</span></span></th>
            <th scope="col">{{ t('scoreboard.winRate') }}</th>
            <th scope="col">{{ t('scoreboard.topGames') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in ranked" :key="s.id" :class="{ muted: s.archived }">
            <td>{{ ['🥇', '🥈', '🥉'][s.rank - 1] ?? s.rank }}</td>
            <td><ColorDot :color="s.color" />{{ s.name }}</td>
            <td><strong>{{ s.wins }}</strong></td>
            <td>{{ s.plays }}</td>
            <td>{{ percent.format(s.wins / s.plays) }}</td>
            <td>
              <!-- At most 3: ties for most wins can list many games. -->
              <template v-for="(g, i) in s.top_games.slice(0, 3)" :key="g.game_id">
                <template v-if="i">, </template><RouterLink :to="`/games/${g.game_id}`"><GameIcon :src="g.image" />{{ g.name }}</RouterLink>
              </template>
              <template v-if="s.top_games.length === 0">-</template>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p class="muted"><small>{{ t('scoreboard.hint') }}</small></p>
  </template>
</template>
