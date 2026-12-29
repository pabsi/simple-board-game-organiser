<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, type Game, type Member, type Session, type SessionListQuery } from '../api'
import PlayerList from '../components/PlayerList.vue'
import GameIcon from '../components/GameIcon.vue'
import ShareMenu from '../components/ShareMenu.vue'
import { parseDate, todayISO } from '../dates'
import { useErrorMessages } from '../errors'
import { useGameFormat } from '../format'
import { useSessionIcs } from '../ics'
import { isAdmin } from '../setup'

const { t, d } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage } = useErrorMessages()
const fmt = useGameFormat()
const downloadIcs = useSessionIcs()

const sessions = ref<Session[]>([])
const games = ref<Game[]>([])
const members = ref<Member[]>([])
const loading = ref(true)
/** The session whose notes the notes dialog shows. */
const notesOf = ref<Session | null>(null)
const notesDialog = ref<HTMLDialogElement>()
function showNotes(s: Session) {
  notesOf.value = s
  notesDialog.value?.showModal()
}
const error = ref('')

/** Filters live in the URL so reload and back/forward keep them. */
const query = computed<SessionListQuery>(() => {
  const num = (v: unknown) => (typeof v === 'string' && /^\d+$/.test(v) ? Number(v) : undefined)
  const date = (v: unknown) => (typeof v === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : undefined)
  return { game_id: num(route.query.game_id), member_id: num(route.query.member_id), from: date(route.query.from), to: date(route.query.to) }
})
const hasFilters = computed(() => Object.values(query.value).some((v) => v !== undefined))
const today = todayISO()
/** Scheduled sessions (future dates, R13) are listed but not counted. */
const played = computed(() => sessions.value.filter((s) => s.played_on <= today))
const totalMinutes = computed(() => played.value.reduce((sum, s) => sum + s.duration_minutes, 0))

function update(patch: Partial<SessionListQuery>) {
  const q: Record<string, string> = {}
  for (const [k, v] of Object.entries({ ...query.value, ...patch })) {
    if (v !== undefined && v !== '') q[k] = String(v)
  }
  router.replace({ query: q })
}

function selected(e: Event): number | undefined {
  const v = (e.target as HTMLSelectElement).value
  return v ? Number(v) : undefined
}

let loadSeq = 0
async function load() {
  const mine = ++loadSeq // only the latest request's answer is shown, whatever order they arrive in
  loading.value = true
  error.value = ''
  try {
    const found = await api.listSessions(query.value)
    if (mine === loadSeq) sessions.value = found
  } catch (err) {
    if (mine === loadSeq) error.value = errorMessage(err)
  } finally {
    if (mine === loadSeq) loading.value = false
  }
}

watch(query, load, { deep: true })
onMounted(async () => {
  load()
  ;[games.value, members.value] = await Promise.all([
    api.listGames({ archived: 'all' }).catch(() => []),
    api.listMembers().catch(() => []),
  ])
})
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <hgroup>
        <h1>{{ t('sessions.title') }}</h1>
        <p v-if="sessions.length > 0 && !error">{{ t('sessions.summary', { n: played.length, time: fmt.duration(totalMinutes) }, played.length) }}</p>
      </hgroup>
      <div v-if="isAdmin" class="actions">
        <RouterLink
          to="/sessions/new"
          role="button"
          class="icon-button"
          :aria-label="t('sessions.add')"
          :data-tooltip="t('sessions.add')"
        >📝➕</RouterLink>
      </div>
    </article>
  </header>

  <form class="filters session-filters" @submit.prevent>
    <select :value="query.game_id ?? ''" :aria-label="t('sessions.fields.game')" @change="update({ game_id: selected($event) })">
      <option value="">{{ t('sessions.allGames') }}</option>
      <option v-for="g in games" :key="g.id" :value="g.id">{{ g.name }}</option>
    </select>
    <select :value="query.member_id ?? ''" :aria-label="t('sessions.fields.player')" @change="update({ member_id: selected($event) })">
      <option value="">{{ t('sessions.allPlayers') }}</option>
      <option v-for="m in members" :key="m.id" :value="m.id">{{ m.name }}</option>
    </select>
    <label>
      {{ t('sessions.from') }}
      <input type="date" :value="query.from ?? ''" @change="update({ from: ($event.target as HTMLInputElement).value || undefined })" />
    </label>
    <label>
      {{ t('sessions.to') }}
      <input type="date" :value="query.to ?? ''" @change="update({ to: ($event.target as HTMLInputElement).value || undefined })" />
    </label>
    <button v-if="hasFilters" type="button" class="secondary outline" @click="router.replace({ query: {} })">
      {{ t('games.clearFilters') }}
    </button>
  </form>

  <p v-if="loading && sessions.length === 0" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="error" role="alert" class="error">{{ error }}</p>
  <article v-else-if="sessions.length === 0">
    <p>{{ hasFilters ? t('sessions.noMatches') : t('sessions.empty') }}</p>
    <RouterLink v-if="isAdmin && !hasFilters" to="/sessions/new" role="button">{{ t('sessions.addFirst') }}</RouterLink>
  </article>
  <template v-else>
    <table class="responsive striped sessions-table">
      <thead>
        <tr>
          <th scope="col" class="date-cell">{{ t('sessions.fields.playedOn') }}</th>
          <th scope="col">{{ t('sessions.fields.game') }}</th>
          <th scope="col">{{ t('sessions.fields.players') }}</th>
          <th scope="col">{{ t('sessions.fields.duration') }}</th>
          <th scope="col" class="notes-icon">{{ t('sessions.fields.notes') }}</th>
          <th scope="col">{{ t('common.actions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="s in sessions" :key="s.id">
          <td class="date-cell">
            <!-- Scheduled: a tooltip on wide screens (focusable for keyboard users), "(scheduled)" on phones;
                 the hidden text is for screen readers, which skip tooltips. -->
            <span v-if="s.played_on > today" class="scheduled" tabindex="0" :data-tooltip="t('sessions.scheduled')">{{ d(parseDate(s.played_on), 'short') }}</span>
            <template v-else>{{ d(parseDate(s.played_on), 'short') }}</template>
            <span class="narrow-only"> ({{ s.played_on > today ? t('sessions.scheduledShort') : fmt.duration(s.duration_minutes) }})</span>
            <span v-if="s.played_on > today" class="wide-only visually-hidden"> ({{ t('sessions.scheduledShort') }})</span>
          </td>
          <td><RouterLink :to="`/games/${s.game_id}`"><GameIcon :src="s.game_image" />{{ s.game_name }}</RouterLink></td>
          <td><PlayerList :players="s.players" /></td>
          <td><span class="cell-label">{{ t('sessions.fields.duration') }}: </span>{{ fmt.duration(s.duration_minutes) }}</td>
          <td class="notes-icon">
            <button
              v-if="s.notes"
              type="button"
              class="icon-button"
              aria-haspopup="dialog"
              :aria-label="t('sessions.fields.notes')"
              :data-tooltip="t('sessions.fields.notes')"
              @click="showNotes(s)"
            >📄</button>
          </td>
          <td>
            <RouterLink
              v-if="isAdmin"
              :to="{ path: `/sessions/${s.id}/edit`, query: { return: route.fullPath } }"
              role="button"
              class="icon-button"
              :aria-label="t('common.edit')"
              :data-tooltip="t('common.edit')"
            >✏️</RouterLink>
            <button
              v-if="s.played_on > today"
              type="button"
              class="icon-button"
              :aria-label="t('sessions.addToCalendar')"
              :data-tooltip="t('sessions.addToCalendar')"
              @click="downloadIcs(s)"
            >📅</button>
            <ShareMenu v-if="s.played_on > today" :session="s" :game-link="games.find((g) => g.id === s.game_id)?.link" icon-only />
          </td>
        </tr>
      </tbody>
    </table>
  </template>

  <!-- Native <dialog>: focus trap and Escape for free; a click on the backdrop closes it. -->
  <dialog ref="notesDialog" class="notes-dialog" aria-labelledby="notes-dialog-title" @click.self="notesDialog?.close()">
    <article v-if="notesOf">
      <header>
        <button type="button" rel="prev" :aria-label="t('common.close')" @click="notesDialog?.close()"></button>
        <strong id="notes-dialog-title">{{ notesOf.game_name }}, {{ d(parseDate(notesOf.played_on), 'short') }}</strong>
      </header>
      <p>{{ notesOf.notes }}</p>
    </article>
  </dialog>
</template>
