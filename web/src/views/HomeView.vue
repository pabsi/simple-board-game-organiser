<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, type Score, type Session, type Stats } from '../api'
import ColorDot from '../components/ColorDot.vue'
import StarDisplay from '../components/StarDisplay.vue'
import GameIcon from '../components/GameIcon.vue'
import { parseDate } from '../dates'
import { useErrorMessages } from '../errors'
import { useGameFormat } from '../format'
import { rankScores } from '../scoreboard'

const { t, d, n } = useI18n()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

const stats = ref<Stats | null>(null)
const recent = ref<Session[]>([])
const scores = ref<Score[]>([])
/** First 3 rows of the scoreboard (a tie at 3rd place is cut, like the scoreboard's order). */
const topWinners = computed(() => rankScores(scores.value).slice(0, 3))
const error = ref('')
const isEmpty = computed(() => stats.value?.active_games === 0 && stats.value.sessions === 0)

function playerNames(s: Session) {
  return s.players.map((p) => (p.won ? `${p.name} 🏆` : p.name)).join(', ')
}

onMounted(async () => {
  try {
    const [s, sessions, board] = await Promise.all([api.getStats(), api.listSessions(), api.getScoreboard()])
    stats.value = s
    scores.value = board
    recent.value = sessions.slice(0, 10) // newest first
  } catch (err) {
    error.value = errorMessage(err)
  }
})
</script>

<template>
  <div class="home">
    <div>
      <header class="page-header">
        <h1>{{ t('home.heading') }}</h1>
      </header>

      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <p v-else-if="!stats" aria-busy="true">{{ t('common.loading') }}</p>
      <article v-else-if="isEmpty">
        <p>{{ t('home.noGames') }}</p>
        <RouterLink to="/games/new" role="button">{{ t('games.addFirst') }}</RouterLink>
      </article>
      <template v-else>
        <div class="stat-tiles">
          <!-- The Games and Sessions pages are reached from these tiles (no menu entries). -->
          <RouterLink to="/games" class="stat-link">
            <article>
              <p class="stat-value">{{ stats.active_games }}</p>
              <p class="muted">{{ t('home.games', stats.active_games) }}</p>
            </article>
          </RouterLink>
          <RouterLink to="/sessions" class="stat-link">
            <article>
              <p class="stat-value">{{ stats.sessions }}</p>
              <p class="muted">{{ t('home.sessions', stats.sessions) }}</p>
            </article>
          </RouterLink>
          <article>
            <p class="stat-value">{{ fmt.duration(stats.total_minutes) }}</p>
            <p class="muted">{{ t('home.playtime') }}</p>
          </article>
        </div>

        <div class="dashboard">
          <article>
            <header><strong>{{ t('home.mostPlayed') }}</strong></header>
            <ol v-if="stats.most_played.length">
              <li v-for="g in stats.most_played" :key="g.id">
                <!-- Trimmed so the play count stays on the same line; screen readers get the full name. -->
                <RouterLink :to="`/games/${g.id}`" :title="g.name"><GameIcon :src="g.image" /><span aria-hidden="true">{{ [...g.name].length > 25 ? `${[...g.name].slice(0, 25).join('')}…` : g.name }}</span><span class="visually-hidden">{{ g.name }}</span></RouterLink>
                <span class="muted push-right">
                  <span aria-hidden="true">({{ g.session_count }})</span>
                  <span class="visually-hidden">{{ t('games.plays', { n: g.session_count }, g.session_count) }}</span>
                </span>
              </li>
            </ol>
            <p v-else class="muted">{{ t('home.noSessions') }}</p>
          </article>

          <article>
            <header><strong>{{ t('home.topRated') }}</strong></header>
            <ol v-if="stats.top_rated.length">
              <li v-for="g in stats.top_rated" :key="g.id">
                <RouterLink :to="`/games/${g.id}`"><GameIcon :src="g.image" />{{ g.name }}</RouterLink>
                <StarDisplay class="push-right" :avg="g.avg_rating" :count="g.rating_count" />
              </li>
            </ol>
            <p v-else class="muted">{{ t('home.noRatings') }}</p>
          </article>

          <article>
            <header><strong>{{ t('home.leastRecent') }}</strong></header>
            <ul v-if="stats.least_recently_played.length">
              <li v-for="g in stats.least_recently_played" :key="g.id">
                <RouterLink :to="`/games/${g.id}`"><GameIcon :src="g.image" />{{ g.name }}</RouterLink>
                <span class="muted">
                  · {{ g.last_played_on ? d(parseDate(g.last_played_on), 'short') : t('games.never') }}
                </span>
              </li>
            </ul>
            <p v-else class="muted">{{ t('sessions.noGames') }}</p>
          </article>

          <article>
            <header><strong>{{ t('home.favorites') }}</strong></header>
            <ul v-if="stats.member_favorites.length" class="favorites">
              <li v-for="m in stats.member_favorites" :key="m.member_id">
                <ColorDot :color="m.color" /><strong>{{ m.name }}</strong>:
                <template v-for="(g, i) in m.games" :key="g.game_id">
                  <RouterLink :to="`/games/${g.game_id}`"><GameIcon :src="g.image" />{{ g.name }}</RouterLink>
                  <span class="muted"> ({{ g.stars }}★)</span><template v-if="i < m.games.length - 1">, </template>
                </template>
              </li>
            </ul>
            <p v-else class="muted">{{ t('home.noFavorites') }}</p>
          </article>
        </div>
      </template>
    </div>

    <!-- Right-hand column on wide screens (≥1800px); below the cards otherwise. -->
    <div v-if="stats && !isEmpty" class="home-side">
      <section class="home-winners">
        <header class="page-header">
          <h2>{{ t('home.topWinners') }}</h2>
        </header>
        <p v-if="topWinners.length === 0" class="muted">{{ t('scoreboard.empty') }}</p>
        <table v-else class="striped">
          <thead>
            <tr>
              <th scope="col">{{ t('scoreboard.rank') }}</th>
              <th scope="col">{{ t('scoreboard.player') }}</th>
              <th scope="col">{{ t('scoreboard.wins') }}</th>
              <th scope="col">{{ t('scoreboard.winRate') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="s in topWinners" :key="s.id" :class="{ muted: s.archived }">
              <td>{{ s.rank }}</td>
              <td><ColorDot :color="s.color" />{{ s.name }}</td>
              <td><strong>{{ s.wins }}</strong></td>
              <td>{{ n(s.wins / s.plays, { style: 'percent', maximumFractionDigits: 0 }) }}</td>
            </tr>
          </tbody>
        </table>
        <p><RouterLink to="/scoreboards">{{ t('home.fullScoreboard') }} →</RouterLink></p>
      </section>

      <section class="home-recent">
        <header class="page-header">
          <h2>{{ t('home.recent') }}</h2>
        </header>
        <p v-if="recent.length === 0" class="muted">{{ t('home.noSessions') }}</p>
        <table v-else class="striped">
          <tbody>
            <tr v-for="s in recent" :key="s.id">
              <td>{{ d(parseDate(s.played_on), 'short') }}</td>
              <td><RouterLink :to="`/games/${s.game_id}`"><GameIcon :src="s.game_image" />{{ s.game_name }}</RouterLink></td>
              <td>
                <!-- Pico tooltip on hover/focus; screen readers get the names as hidden text. -->
                <span tabindex="0" :data-tooltip="playerNames(s)">
                  {{ t('home.playerCount', s.players.length) }}<span class="visually-hidden">: {{ playerNames(s) }}</span>
                </span>
              </td>
              <td>{{ fmt.duration(s.duration_minutes) }}</td>
            </tr>
          </tbody>
        </table>
      </section>
    </div>
  </div>
</template>
