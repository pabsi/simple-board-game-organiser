<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { type LocationQuery, useRoute, useRouter } from 'vue-router'
import { api, GAME_SORTS, type Game, type GameListQuery, type GameSort, type SortOrder } from '../api'
import { useErrorMessages } from '../errors'
import { parseDate } from '../dates'
import { useGameFormat } from '../format'
import { isAdmin } from '../setup'
import StarDisplay from '../components/StarDisplay.vue'
import StarRating from '../components/StarRating.vue'
import GameIcon from '../components/GameIcon.vue'

const { t, d } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

// The phone card layout's breakpoint in style.css: compact dates there.
const narrowQuery = matchMedia('(max-width: 900px)')
const narrow = ref(narrowQuery.matches)
const onNarrow = (e: MediaQueryListEvent) => (narrow.value = e.matches)
narrowQuery.addEventListener('change', onNarrow)
onUnmounted(() => narrowQuery.removeEventListener('change', onNarrow))
/** dd/mm/yyyy on phones whatever the language (en-GB's numeric order), the short localized date otherwise. */
const date = (x: Date) => (narrow.value ? x.toLocaleDateString('en-GB') : d(x, 'short'))

/** My games as a grid of covers or the table; the table unless the user picked the grid (kept like the theme). */
const VIEW_KEY = 'gamesView'
const grid = ref(localStorage.getItem(VIEW_KEY) === 'grid')
function toggleView() {
  grid.value = !grid.value
  localStorage.setItem(VIEW_KEY, grid.value ? 'grid' : 'list')
}

/** Grid cards lean towards the mouse: they turn to face the pointer, up to 8° each way (CSS reads the angles). */
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)')
function tilt(e: PointerEvent) {
  if (e.pointerType !== 'mouse' || reducedMotion.matches) return
  const card = e.currentTarget as HTMLElement
  const r = card.getBoundingClientRect()
  // -0.5 to 0.5 from the card's centre.
  const x = (e.clientX - r.left) / r.width - 0.5
  const y = (e.clientY - r.top) / r.height - 0.5
  card.style.setProperty('--tilt-x', `${-y * 16}deg`)
  card.style.setProperty('--tilt-y', `${x * 16}deg`)
}
function untilt(e: PointerEvent) {
  const card = e.currentTarget as HTMLElement
  card.style.removeProperty('--tilt-x')
  card.style.removeProperty('--tilt-y')
}

const owned = ref<Game[]>([])
const notOwned = ref<Game[]>([])
const labels = ref<string[]>([])
const loading = ref(true)
const error = ref('')
const search = ref('')

function isSort(v: unknown): v is GameSort {
  return GAME_SORTS.includes(v as GameSort)
}

/** Advanced filters: applied here, to the games the server sent, so they are not sent to it. */
interface AdvancedFilters {
  players?: number
  max_minutes?: number
  min_rating?: number
  online?: boolean
}
type Filters = Required<Pick<GameListQuery, 'sort' | 'order'>> & GameListQuery & AdvancedFilters

/** Filters and sort live in the URL so reload and back/forward keep them. */
function fromQuery(q: LocationQuery): Filters {
  const str = (v: unknown) => (typeof v === 'string' ? v : '')
  const num = (v: unknown) => (str(v) !== '' && Number.isFinite(Number(v)) ? Number(v) : undefined)
  return {
    players: num(q.players),
    max_minutes: num(q.max_minutes),
    min_rating: num(q.min_rating),
    online: q.online === 'true' || undefined,
    q: str(q.q),
    label: [q.label ?? []].flat().filter((l): l is string => typeof l === 'string' && l !== ''),
    archived: q.archived === 'all' ? 'all' : undefined,
    sort: isSort(q.sort) ? q.sort : 'name',
    order: q.order === 'desc' ? 'desc' : 'asc',
  }
}

const query = computed(() => fromQuery(route.query))

/** Table columns; those with a sort have a clickable header. */
const COLUMNS: { label: string; sort?: GameSort }[] = [
  { label: 'games.fields.name', sort: 'name' },
  { label: 'games.fields.players', sort: 'players' },
  { label: 'games.fields.estMinutes', sort: 'duration' },
  { label: 'games.avgDuration', sort: 'avg_duration' },
  { label: 'games.sorts.plays', sort: 'plays' },
  { label: 'games.lastPlayed', sort: 'last_played' },
  { label: 'ratings.title', sort: 'rating' },
  { label: 'games.fields.labels' },
]

/** Header click: descending, then ascending, then back to the default (name A→Z). */
function sortBy(col: GameSort) {
  const { sort, order } = query.value
  // Name ascending is the default, so a click on Name there starts at descending.
  if (sort !== col || (col === 'name' && order === 'asc')) return update({ sort: col, order: 'desc' })
  update(order === 'desc' ? { order: 'asc' } : { sort: 'name', order: 'asc' })
}

function ariaSort(col?: GameSort) {
  if (!col || query.value.sort !== col) return undefined
  return query.value.order === 'asc' ? 'ascending' : 'descending'
}
const hasAdvanced = computed(() => {
  const { players, max_minutes, min_rating, online } = query.value
  return players !== undefined || max_minutes !== undefined || min_rating !== undefined || Boolean(online)
})
const hasFilters = computed(() => Boolean(query.value.q || query.value.label?.length || hasAdvanced.value))
/** Opened on load when one of its filters is set; then only the user, or "Clear filters", closes it. */
const advancedOpen = ref(hasAdvanced.value || query.value.archived === 'all')

/** A game with an unknown value (no player counts, duration or ratings) does not match that filter. */
function matchesAdvanced(g: Game, f: AdvancedFilters): boolean {
  const { players, max_minutes, min_rating } = f
  if (players !== undefined) {
    if (g.min_players === null && g.max_players === null) return false
    // One bound only: "2+" or "up to 4".
    if (players < (g.min_players ?? 1) || players > (g.max_players ?? Infinity)) return false
  }
  if (max_minutes !== undefined && (g.est_minutes === null || g.est_minutes > max_minutes)) return false
  if (min_rating !== undefined && (g.avg_rating === null || g.avg_rating < min_rating)) return false
  return !f.online || Boolean(g.online_game_url)
}
const shownOwned = computed(() => owned.value.filter((g) => matchesAdvanced(g, query.value)))

/** A number field's value for the URL: empty clears the filter. */
const numberValue = (e: Event) => (e.target as HTMLInputElement).value === '' ? undefined : (e.target as HTMLInputElement).valueAsNumber

function update(patch: Partial<Filters>) {
  const next = { ...query.value, ...patch }
  const q: Record<string, string | string[]> = {}
  for (const [k, v] of Object.entries(next)) {
    if (Array.isArray(v)) q[k] = v
    else if (v !== undefined && v !== '' && v !== false) q[k] = String(v)
  }
  router.replace({ query: q })
}

function clearFilters() {
  advancedOpen.value = false
  search.value = ''
  update({ q: '', label: [], archived: undefined, players: undefined, max_minutes: undefined, min_rating: undefined, online: undefined })
}

function toggleLabel(label: string, on: boolean) {
  const current = query.value.label ?? []
  update({ label: on ? [...current, label] : current.filter((l) => l !== label) })
}

/** A label in the table adds to the label filter, keeping the other filters; sorted by name. */
function labelLink(label: string) {
  const current = query.value.label ?? []
  return { query: { ...route.query, label: current.includes(label) ? current : [...current, label], sort: 'name', order: 'asc' } }
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  clearTimeout(searchTimer)
  // Typing the text the URL already has (e.g. after Back) is not a new search.
  if (value.trim() === (query.value.q ?? '')) return
  searchTimer = setTimeout(() => update({ q: value.trim() }), 250)
})
onUnmounted(() => clearTimeout(searchTimer))
// Back/forward and "Clear filters" change the URL: show its text in the box.
watch(
  () => query.value.q,
  (q) => {
    if (search.value.trim() !== (q ?? '')) search.value = q ?? ''
  },
)

let loadSeq = 0
async function load() {
  const mine = ++loadSeq // only the latest request's answer is shown, whatever order they arrive in
  loading.value = true
  error.value = ''
  try {
    // The filters narrow only your games; games you do not own always all show, in the same sort.
    const { sort, order, players, max_minutes, min_rating, online, ...rest } = query.value
    const [filtered, all] = await Promise.all([api.listGames({ ...rest, sort, order }), api.listGames({ sort, order })])
    if (mine === loadSeq) {
      owned.value = filtered.filter((g) => g.owned_by === null)
      notOwned.value = all.filter((g) => g.owned_by !== null)
    }
  } catch (err) {
    if (mine === loadSeq) error.value = errorMessage(err)
  } finally {
    if (mine === loadSeq) loading.value = false
  }
}

// The advanced filters apply here, so only a change to the others asks the server again.
watch(() => {
  const { players, max_minutes, min_rating, online, ...rest } = query.value
  return JSON.stringify(rest)
}, load)
onMounted(async () => {
  search.value = query.value.q ?? ''
  load()
  labels.value = await api.listGameLabels().catch(() => [])
})
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h1>{{ t('games.title') }}</h1>
      <div v-if="isAdmin" class="actions">
        <RouterLink
          to="/games/new"
          role="button"
          class="icon-button"
          :aria-label="t('games.add')"
          :data-tooltip="t('games.add')"
        >🎲➕</RouterLink>
      </div>
    </article>
  </header>

  <search>
  <form class="filters" @submit.prevent>
    <input v-model="search" type="search" :placeholder="t('games.search')" :aria-label="t('games.search')" />
    <details class="dropdown labels-filter">
      <summary><span class="visually-hidden">{{ t('games.fields.labels') }}: </span>{{ query.label?.join(', ') || t('games.allLabels') }}</summary>
      <ul>
        <li v-for="label in labels" :key="label">
          <label>
            <input
              type="checkbox"
              :checked="query.label?.includes(label)"
              @change="toggleLabel(label, ($event.target as HTMLInputElement).checked)"
            />
            {{ label }}
          </label>
        </li>
      </ul>
    </details>
    <button type="button" class="secondary outline" :disabled="!hasFilters && !query.archived" @click="clearFilters">
      {{ t('games.clearFilters') }}
    </button>
    <!-- Only below 900px, where the table hides its clickable headers. -->
    <div class="sort">
      <select
        :value="query.sort"
        :aria-label="t('games.sortBy')"
        @change="update({ sort: ($event.target as HTMLSelectElement).value as GameSort })"
      >
        <option v-for="s in GAME_SORTS" :key="s" :value="s">{{ t(`games.sorts.${s}`) }}</option>
      </select>
      <select
        :value="query.order"
        :aria-label="t('games.order')"
        @change="update({ order: ($event.target as HTMLSelectElement).value as SortOrder })"
      >
        <option value="asc">{{ t('games.asc') }}</option>
        <option value="desc">{{ t('games.desc') }}</option>
      </select>
    </div>
    <!-- Full width, under the row above. -->
    <details
      class="accordion advanced-filters"
      :open="advancedOpen"
      @toggle="advancedOpen = ($event.target as HTMLDetailsElement).open"
    >
      <summary>{{ t('games.advancedFilters') }}</summary>
      <div class="grid">
        <label>
          {{ t('games.filterPlayers') }}
          <input type="number" min="1" step="1" inputmode="numeric" :value="query.players" @input="update({ players: numberValue($event) })" />
        </label>
        <label>
          {{ t('games.filterMaxMinutes') }}
          <input type="number" min="1" step="1" inputmode="numeric" :value="query.max_minutes" @input="update({ max_minutes: numberValue($event) })" />
        </label>
        <!-- The stars' fieldset names itself for screen readers; this text is for sight only. -->
        <div class="min-rating">
          <span aria-hidden="true">{{ t('games.filterMinRating') }}</span>
          <StarRating
            id="min-rating"
            :model-value="query.min_rating ?? null"
            :label="t('games.filterMinRating')"
            clearable
            @update:model-value="update({ min_rating: $event || undefined })"
          />
        </div>
      </div>
      <label>
        <input
          type="checkbox"
          role="switch"
          :checked="query.online"
          @change="update({ online: ($event.target as HTMLInputElement).checked || undefined })"
        />
        {{ t('games.filterOnline') }}
      </label>
      <label>
        <input
          type="checkbox"
          role="switch"
          :checked="query.archived === 'all'"
          @change="update({ archived: ($event.target as HTMLInputElement).checked ? 'all' : undefined })"
        />
        {{ t('games.archivedFilter') }}
      </label>
    </details>
  </form>
  </search>

  <p v-if="loading && owned.length + notOwned.length === 0" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <template v-else>
    <section v-for="list in [{ title: 'games.myGames', games: shownOwned }, { title: 'games.notOwned', games: notOwned }]" v-show="list.games.length || list.title === 'games.myGames'" :key="list.title">
      <header class="page-header">
        <article class="title-card">
          <h2>{{ t(list.title) }}</h2>
          <div v-if="list.title === 'games.myGames' && list.games.length" class="actions">
            <button
              type="button"
              class="icon-button view-toggle"
              :aria-label="grid ? t('games.showList') : t('games.showGrid')"
              :data-tooltip="grid ? t('games.showList') : t('games.showGrid')"
              @click="toggleView"
            >
              <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                <path v-if="grid" d="M8 6h13M8 12h13M8 18h13M3 6h.01M3 12h.01M3 18h.01" />
                <path v-else d="M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z" />
              </svg>
            </button>
          </div>
        </article>
      </header>
      <template v-if="list.games.length === 0">
        <article v-if="hasFilters">
          <p>{{ t('games.noMatches') }}</p>
          <button type="button" class="secondary" @click="clearFilters">{{ t('games.clearFilters') }}</button>
        </article>
        <article v-else>
          <p>{{ t('games.empty') }}</p>
          <RouterLink v-if="isAdmin" to="/games/new" role="button">{{ t('games.addFirst') }}</RouterLink>
        </article>
      </template>
      <!-- Covers fit, uncropped, in same-size boxes, so the grid lines up whatever their shapes. -->
      <ul v-else-if="grid && list.title === 'games.myGames'" class="game-grid">
        <li v-for="g in list.games" :key="g.id" :class="{ 'is-archived': g.archived_at }">
          <RouterLink :to="{ path: `/games/${g.id}`, query: route.query }" @pointermove="tilt" @pointerleave="untilt">
            <span class="game-grid-cover">
              <!-- Decorative: the name follows. Hidden if the remote picture fails, leaving the empty box. -->
              <img
                v-if="g.image"
                :src="g.image"
                alt=""
                loading="lazy"
                referrerpolicy="no-referrer"
                @error="($event.target as HTMLImageElement).hidden = true"
              />
            </span>
            {{ g.name }}
          </RouterLink>
        </li>
      </ul>
      <!-- Scrolls sideways on its own when ten columns do not fit, instead of widening the page. -->
      <div v-else class="overflow-auto">
        <table class="responsive striped games-table">
          <thead>
            <tr>
              <th v-for="c in COLUMNS" :key="c.label" scope="col" :aria-sort="ariaSort(c.sort)">
                <button v-if="c.sort" type="button" class="sort-header" @click="sortBy(c.sort)">
                  {{ t(c.label) }}<span v-if="ariaSort(c.sort)" aria-hidden="true">{{ query.order === 'asc' ? '\u00a0↑' : '\u00a0↓' }}</span>
                </button>
                <template v-else>{{ t(c.label) }}</template>
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="g in list.games" :key="g.id" :class="{ 'is-archived': g.archived_at }">
              <td>
                <RouterLink :to="{ path: `/games/${g.id}`, query: route.query }"><GameIcon :src="g.image" /><strong>{{ g.name }}</strong></RouterLink>
                <span v-if="g.archived_at" class="badge muted">{{ t('games.archived') }}</span>
              </td>
              <td><span class="cell-label"><span aria-hidden="true">👥</span><span class="visually-hidden">{{ t('games.fields.players') }}</span></span>{{ fmt.players(g.min_players, g.max_players) }}</td>
              <td><span class="cell-label"><span aria-hidden="true">🕒</span><span class="visually-hidden">{{ t('games.fields.estMinutes') }}</span></span>{{ fmt.duration(g.est_minutes) }}</td>
              <td><span class="cell-label"><span aria-hidden="true">⏱️</span><span class="visually-hidden">{{ t('games.avgDuration') }}</span></span>{{ fmt.duration(g.avg_minutes) }}</td>
              <td><span class="cell-label"><span aria-hidden="true">🎲</span><span class="visually-hidden">{{ t('games.sorts.plays') }}</span></span>{{ g.session_count }}</td>
              <td>
                <span class="cell-label"><span aria-hidden="true">📅</span><span class="visually-hidden">{{ t('games.lastPlayed') }}</span></span>
                {{ g.last_played_on ? date(parseDate(g.last_played_on)) : t('games.never') }}
              </td>
              <td>
                <span class="cell-label"><span aria-hidden="true">⭐</span><span class="visually-hidden">{{ t('ratings.title') }}</span></span>
                <template v-if="g.avg_rating === null">—</template>
                <StarDisplay v-else :avg="g.avg_rating" :count="g.rating_count" />
              </td>
              <td>
                <span class="cell-label visually-hidden">{{ t('games.fields.labels') }}: </span>
                <ul v-if="g.labels.length" class="label-chips">
                  <li v-for="l in g.labels" :key="l"><RouterLink :to="labelLink(l)">{{ l }}</RouterLink></li>
                </ul>
                <template v-else>—</template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </template>
</template>
