<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { type LocationQuery, useRoute, useRouter } from 'vue-router'
import { api, GAME_SORTS, type Game, type GameListQuery, type GameSort, type SortOrder } from '../api'
import { useErrorMessages } from '../errors'
import { parseDate } from '../dates'
import { useGameFormat } from '../format'
import StarDisplay from '../components/StarDisplay.vue'
import GameIcon from '../components/GameIcon.vue'

const SORT_STORAGE_KEY = 'games.sort'

const { t, d } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

// The phone card layout's breakpoint in style.css: compact dates, ratings and extras there.
const narrowQuery = matchMedia('(max-width: 900px)')
const narrow = ref(narrowQuery.matches)
const onNarrow = (e: MediaQueryListEvent) => (narrow.value = e.matches)
narrowQuery.addEventListener('change', onNarrow)
onUnmounted(() => narrowQuery.removeEventListener('change', onNarrow))
/** dd/mm/yyyy on phones whatever the language (en-GB's numeric order), the short localized date otherwise. */
const date = (x: Date) => (narrow.value ? x.toLocaleDateString('en-GB') : d(x, 'short'))

const games = ref<Game[]>([])
const labels = ref<string[]>([])
const loading = ref(true)
const error = ref('')
const search = ref('')

function isSort(v: unknown): v is GameSort {
  return GAME_SORTS.includes(v as GameSort)
}

/** The last chosen sort, remembered per browser. */
function savedSort(): { sort: GameSort; order: SortOrder } {
  try {
    const s = JSON.parse(localStorage.getItem(SORT_STORAGE_KEY) ?? '{}')
    // A sort that no longer exists (e.g. year) falls back to the default, name A→Z.
    if (!isSort(s.sort)) return { sort: 'name', order: 'asc' }
    return { sort: s.sort, order: s.order === 'desc' ? 'desc' : 'asc' }
  } catch {
    return { sort: 'name', order: 'asc' }
  }
}

/** Filters and sort live in the URL so reload and back/forward keep them. */
function fromQuery(q: LocationQuery): Required<Pick<GameListQuery, 'sort' | 'order'>> & GameListQuery {
  const saved = savedSort()
  const str = (v: unknown) => (typeof v === 'string' ? v : '')
  return {
    q: str(q.q),
    label: [q.label ?? []].flat().filter((l): l is string => typeof l === 'string' && l !== ''),
    portable: q.portable === 'true' || undefined,
    coop: q.coop === 'true' || undefined,
    archived: q.archived === 'all' ? 'all' : undefined,
    sort: isSort(q.sort) ? q.sort : saved.sort,
    order: q.order === 'desc' || q.order === 'asc' ? q.order : saved.order,
  }
}

const query = computed(() => fromQuery(route.query))

/** Table columns; those with a sort have a clickable header. */
const COLUMNS: { label: string; sort?: GameSort }[] = [
  { label: 'games.fields.name', sort: 'name' },
  { label: 'games.fields.players', sort: 'players' },
  { label: 'games.fields.estMinutes', sort: 'duration' },
  { label: 'games.sorts.plays', sort: 'plays' },
  { label: 'games.lastPlayed', sort: 'last_played' },
  { label: 'ratings.title', sort: 'rating' },
  { label: 'games.sorts.created', sort: 'created' },
  { label: 'games.extras' },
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
const hasFilters = computed(() => Boolean(query.value.q || query.value.label?.length || query.value.portable || query.value.coop))

function update(patch: Partial<GameListQuery>) {
  const next = { ...query.value, ...patch }
  localStorage.setItem(SORT_STORAGE_KEY, JSON.stringify({ sort: next.sort, order: next.order }))
  const q: Record<string, string | string[]> = {}
  for (const [k, v] of Object.entries(next)) {
    if (Array.isArray(v)) q[k] = v
    else if (v !== undefined && v !== '' && v !== false) q[k] = String(v)
  }
  router.replace({ query: q })
}

function clearFilters() {
  search.value = ''
  update({ q: '', label: [], portable: undefined, coop: undefined, archived: undefined })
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
  searchTimer = setTimeout(() => update({ q: value.trim() }), 250)
})

async function load() {
  loading.value = true
  error.value = ''
  try {
    games.value = await api.listGames(query.value)
  } catch (err) {
    error.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}

watch(query, load, { deep: true })
onMounted(async () => {
  search.value = query.value.q ?? ''
  load()
  labels.value = await api.listGameLabels().catch(() => [])
})
</script>

<template>
  <header class="page-header">
    <h1>{{ t('games.title') }}</h1>
    <RouterLink to="/games/new" role="button">{{ t('games.add') }}</RouterLink>
  </header>

  <search>
  <form class="filters" @submit.prevent>
    <input v-model="search" type="search" :placeholder="t('games.search')" :aria-label="t('games.search')" />
    <details class="dropdown labels-filter">
      <summary :aria-label="t('games.fields.labels')">{{ query.label?.join(', ') || t('games.allLabels') }}</summary>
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
    <label>
      <input type="checkbox" role="switch" :checked="query.coop" @change="update({ coop: ($event.target as HTMLInputElement).checked || undefined })" />
      {{ t('games.coopFilter') }}
    </label>
    <label>
      <input
        type="checkbox"
        role="switch"
        :checked="query.portable"
        @change="update({ portable: ($event.target as HTMLInputElement).checked || undefined })"
      />
      {{ t('games.portableFilter') }}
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
    <button type="button" class="secondary outline small" :disabled="!hasFilters && !query.archived" @click="clearFilters">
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
  </form>
  </search>

  <p v-if="loading && games.length === 0" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <template v-else-if="games.length === 0">
    <article v-if="hasFilters">
      <p>{{ t('games.noMatches') }}</p>
      <button type="button" class="secondary" @click="clearFilters">{{ t('games.clearFilters') }}</button>
    </article>
    <article v-else>
      <p>{{ t('games.empty') }}</p>
      <RouterLink to="/games/new" role="button">{{ t('games.addFirst') }}</RouterLink>
    </article>
  </template>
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
        <tr v-for="g in games" :key="g.id" :class="{ 'is-archived': g.archived_at }">
          <td>
            <RouterLink :to="`/games/${g.id}`"><GameIcon :src="g.image" /><strong>{{ g.name }}</strong></RouterLink>
          </td>
          <td><span class="cell-label"><span aria-hidden="true">👥</span><span class="visually-hidden">{{ t('games.fields.players') }}</span></span>{{ fmt.players(g.min_players, g.max_players) }}</td>
          <td><span class="cell-label"><span aria-hidden="true">🕒</span><span class="visually-hidden">{{ t('games.fields.estMinutes') }}</span></span>{{ fmt.duration(g.est_minutes) }}</td>
          <td><span class="cell-label"><span aria-hidden="true">🎲</span><span class="visually-hidden">{{ t('games.sorts.plays') }}</span></span>{{ g.session_count }}</td>
          <td>
            <span class="cell-label"><span aria-hidden="true">📅</span><span class="visually-hidden">{{ t('games.lastPlayed') }}</span></span>
            {{ g.last_played_on ? date(parseDate(g.last_played_on)) : t('games.never') }}
          </td>
          <td>
            <span class="cell-label"><span aria-hidden="true">⭐</span><span class="visually-hidden">{{ t('ratings.title') }}</span></span>
            <template v-if="narrow && g.avg_rating === null">—</template>
            <StarDisplay v-else :avg="g.avg_rating" :count="g.rating_count" />
          </td>
          <td><span class="cell-label"><span aria-hidden="true">🛒</span><span class="visually-hidden">{{ t('games.sorts.created') }}</span></span>{{ date(new Date(g.created_at)) }}</td>
          <td class="tags">
            <span class="cell-label"><span aria-hidden="true">🧩</span><span class="visually-hidden">{{ t('games.extras') }}</span></span>
            <span v-if="g.is_coop" class="badge" role="img" :aria-label="t('games.coop')">{{ narrow ? '👬' : t('games.coop') }}</span>
            <span v-if="g.portable" class="badge" role="img" :aria-label="t('games.portable')">{{ narrow ? '💼' : t('games.portable') }}</span>
            <span v-if="g.archived_at" class="badge muted">{{ t('games.archived') }}</span>
          </td>
          <td>
            <span class="cell-label visually-hidden">{{ t('games.fields.labels') }}: </span>
            <template v-for="(l, i) in g.labels" :key="l">
              <RouterLink :to="labelLink(l)">{{ l }}</RouterLink><template v-if="i < g.labels.length - 1">, </template>
            </template>
            <template v-if="!g.labels.length">—</template>
          </td>
        </tr>
      </tbody>
    </table>
  </div>
</template>
