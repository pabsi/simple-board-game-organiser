<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Score } from '../api'
import ColorDot from '../components/ColorDot.vue'
import { useErrorMessages } from '../errors'

const { t, locale } = useI18n()
const { errorMessage } = useErrorMessages()

const scores = ref<Score[]>([])
const loading = ref(true)
const error = ref('')

/** Ties (same wins and win rate) share a rank: 1, 2, 2, 4. The API sorts best first. */
const ranked = computed(() =>
  scores.value.map((s, i, all) => {
    let rank = i + 1
    while (rank > 1 && all[rank - 2]!.wins === s.wins && all[rank - 2]!.wins * s.plays === s.wins * all[rank - 2]!.plays) rank--
    return { ...s, rank }
  }),
)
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
  <h1>{{ t('scoreboard.title') }}</h1>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <article v-else-if="scores.length === 0">
    <p>{{ t('scoreboard.empty') }}</p>
    <RouterLink to="/sessions/new" role="button">{{ t('sessions.add') }}</RouterLink>
  </article>
  <template v-else>
    <div class="overflow-auto">
      <table class="striped scoreboard">
        <thead>
          <tr>
            <th scope="col">{{ t('scoreboard.rank') }}</th>
            <th scope="col">{{ t('scoreboard.player') }}</th>
            <th scope="col">{{ t('scoreboard.wins') }}</th>
            <th scope="col">{{ t('scoreboard.plays') }}</th>
            <th scope="col">{{ t('scoreboard.winRate') }}</th>
            <th scope="col">{{ t('scoreboard.topGames') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="s in ranked" :key="s.id" :class="{ muted: s.archived }">
            <td>{{ s.rank }}</td>
            <td><ColorDot :color="s.color" />{{ s.name }}</td>
            <td><strong>{{ s.wins }}</strong></td>
            <td>{{ s.plays }}</td>
            <td>{{ percent.format(s.wins / s.plays) }}</td>
            <td>
              <template v-for="(g, i) in s.top_games" :key="g.game_id">
                <RouterLink :to="`/games/${g.game_id}`">{{ g.name }}</RouterLink><template v-if="i < s.top_games.length - 1">, </template>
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
