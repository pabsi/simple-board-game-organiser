<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { type LocationQuery, useRoute, useRouter } from 'vue-router'
import { api, GAME_SORTS, type Game, type GameListQuery, type GameSort, type SortOrder } from '../api'
import { useErrorMessages } from '../errors'
import { parseDate } from '../dates'
import { useGameFormat } from '../format'
import StarDisplay from '../components/StarDisplay.vue'

const SORT_STORAGE_KEY = 'games.sort'

const { t, d } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()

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
    return { sort: isSort(s.sort) ? s.sort : 'name', order: s.order === 'desc' ? 'desc' : 'asc' }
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
  update({ q: '', label: [], portable: undefined, coop: undefined })
}

function toggleLabel(label: string, on: boolean) {
  const current = query.value.label ?? []
  update({ label: on ? [...current, label] : current.filter((l) => l !== label) })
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
      {{ t('games.coopOnly') }}
    </label>
    <label>
      <input
        type="checkbox"
        role="switch"
        :checked="query.portable"
        @change="update({ portable: ($event.target as HTMLInputElement).checked || undefined })"
      />
      {{ t('games.portableOnly') }}
    </label>
    <label>
      <input
        type="checkbox"
        role="switch"
        :checked="query.archived === 'all'"
        @change="update({ archived: ($event.target as HTMLInputElement).checked ? 'all' : undefined })"
      />
      {{ t('games.showArchived') }}
    </label>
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
  <table v-else class="responsive striped">
    <thead>
      <tr>
        <th scope="col">{{ t('games.fields.name') }}</th>
        <th scope="col">{{ t('games.fields.labels') }}</th>
        <th scope="col">{{ t('games.fields.players') }}</th>
        <th scope="col">{{ t('games.fields.estMinutes') }}</th>
        <th scope="col">{{ t('games.fields.year') }}</th>
        <th scope="col">{{ t('games.lastPlayed') }}</th>
        <th scope="col">{{ t('ratings.title') }}</th>
        <th scope="col"><span class="visually-hidden">{{ t('games.tags') }}</span></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="g in games" :key="g.id" :class="{ 'is-archived': g.archived_at }">
        <td>
          <RouterLink :to="`/games/${g.id}`"><strong>{{ g.name }}</strong></RouterLink>
        </td>
        <td><span class="cell-label">{{ t('games.fields.labels') }}: </span>{{ g.labels.join(', ') || '—' }}</td>
        <td><span class="cell-label">{{ t('games.fields.players') }}: </span>{{ fmt.players(g.min_players, g.max_players) }}</td>
        <td><span class="cell-label">{{ t('games.fields.estMinutes') }}: </span>{{ fmt.duration(g.est_minutes) }}</td>
        <td><span class="cell-label">{{ t('games.fields.year') }}: </span>{{ g.year ?? '—' }}</td>
        <td>
          <span class="cell-label">{{ t('games.lastPlayed') }}: </span>
          <template v-if="g.last_played_on">
            {{ d(parseDate(g.last_played_on), 'short') }}
            <span class="muted">({{ t('games.plays', { n: g.session_count }, g.session_count) }})</span>
          </template>
          <template v-else>{{ t('games.never') }}</template>
        </td>
        <td>
          <span class="cell-label">{{ t('ratings.title') }}: </span>
          <StarDisplay :avg="g.avg_rating" :count="g.rating_count" />
        </td>
        <td class="tags">
          <span v-if="g.is_coop" class="badge">{{ t('games.coop') }}</span>
          <span v-if="g.portable" class="badge">{{ t('games.portable') }}</span>
          <span v-if="g.archived_at" class="badge muted">{{ t('games.archived') }}</span>
        </td>
      </tr>
    </tbody>
  </table>
</template>
