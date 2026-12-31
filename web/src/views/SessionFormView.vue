<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, ApiError, type Game, type Member, type Session } from '../api'
import ColorDot from '../components/ColorDot.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { todayISO } from '../dates'
import { useErrorMessages } from '../errors'
import { type IcsSession, useSessionIcs } from '../ics'
import ShareMenu from '../components/ShareMenu.vue'

const props = defineProps<{ id?: string }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage, fieldMessage } = useErrorMessages()
const downloadIcs = useSessionIcs()

const sessionId = computed(() => (props.id ? Number(props.id) : null))
/** Where to go after saving or deleting; only same-app paths are followed. */
const returnTo = computed(() => {
  const r = route.query.return
  return typeof r === 'string' && r.startsWith('/') && !r.startsWith('//') ? r : '/sessions'
})

const games = ref<Game[]>([])
const members = ref<Member[]>([])
const existing = ref<Session | null>(null)
const loading = ref(true)
const saving = ref(false)
const deleting = ref(false)
const confirmDelete = ref(false)
const formError = ref('')
const errors = ref<Record<string, string>>({})

const form = reactive({
  game_id: '' as number | '',
  played_on: todayISO(route.query.scheduled ? 1 : 0),
  duration_minutes: '' as number | '',
  notes: '',
  member_ids: [] as number[],
  winner_ids: [] as number[],
})
/** A future date schedules the session (R13): it has no winners yet. */
const scheduled = computed(() => form.played_on > todayISO())

/** Whether the user typed a duration, so picking a game does not overwrite it. */
let durationTouched = false

/** Active games, plus the session's current game if it has been archived since. */
const gameOptions = computed(() =>
  games.value.filter((g) => !g.archived_at || g.id === existing.value?.game_id),
)
/** Active members, plus archived members who already played in this session (R2). */
const memberOptions = computed(() =>
  members.value.filter((m) => !m.archived_at || existing.value?.players.some((p) => p.id === m.id)),
)

/** Players shown in the dropdown: those whose name contains the typed text. */
const playerFilter = ref('')
const filteredMembers = computed(() => {
  const typed = playerFilter.value.trim().toLocaleLowerCase()
  return memberOptions.value.filter((m) => m.name.toLocaleLowerCase().includes(typed))
})

/** Winners are picked from the session's players (R12). */
const winnerOptions = computed(() => memberOptions.value.filter((m) => form.member_ids.includes(m.id)))
watch(
  () => form.member_ids,
  (ids) => (form.winner_ids = form.winner_ids.filter((id) => ids.includes(id))),
)

watch(
  () => form.game_id,
  (id) => {
    const g = games.value.find((g) => g.id === id)
    if (g?.est_minutes && !durationTouched) form.duration_minutes = g.est_minutes
  },
)

/** A scheduled session lasts the game's default duration; editable only when the game has none. */
const gameMinutes = computed(() => games.value.find((g) => g.id === form.game_id)?.est_minutes ?? null)
const durationLocked = computed(() => scheduled.value && gameMinutes.value !== null)
watch(
  () => durationLocked.value && gameMinutes.value,
  (m) => {
    if (m) form.duration_minutes = m
  },
)

onMounted(async () => {
  try {
    const [g, m, s] = await Promise.all([
      api.listGames({ archived: 'all' }),
      api.listMembers(),
      sessionId.value === null ? Promise.resolve(null) : api.getSession(sessionId.value),
    ])
    games.value = g
    members.value = m
    existing.value = s
    if (s) {
      durationTouched = true
      Object.assign(form, {
        game_id: s.game_id,
        played_on: s.played_on,
        duration_minutes: s.duration_minutes,
        notes: s.notes ?? '',
        member_ids: s.players.map((p) => p.id),
        winner_ids: s.players.filter((p) => p.won).map((p) => p.id),
      })
    } else {
      const preset = Number(route.query.game_id)
      if (gameOptions.value.some((g) => g.id === preset)) form.game_id = preset
    }
  } catch (err) {
    formError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})

function validate(): boolean {
  const e: Record<string, string> = {}
  if (form.game_id === '') e.game_id = 'required'
  if (!form.played_on) e.played_on = 'required'
  const minutes = Number(form.duration_minutes)
  if (form.duration_minutes === '' || !Number.isInteger(minutes) || minutes < 1 || minutes > 1440) {
    e.duration_minutes = 'out_of_range'
  }
  if (form.member_ids.length === 0) e.member_ids = 'required'
  errors.value = e
  return Object.keys(e).length === 0
}

async function save() {
  formError.value = ''
  if (!validate()) return
  saving.value = true
  const input = {
    game_id: Number(form.game_id),
    played_on: form.played_on,
    duration_minutes: Number(form.duration_minutes),
    notes: form.notes.trim() || null,
    member_ids: form.member_ids,
    winner_ids: scheduled.value ? [] : form.winner_ids,
  }
  try {
    if (sessionId.value === null) await api.createSession(input)
    else await api.updateSession(sessionId.value, input)
    await router.push(returnTo.value)
  } catch (err) {
    if (err instanceof ApiError && err.code === 'validation_failed') errors.value = err.fields
    else formError.value = errorMessage(err)
  } finally {
    saving.value = false
  }
}

async function remove() {
  if (sessionId.value === null) return
  deleting.value = true
  try {
    await api.deleteSession(sessionId.value)
    confirmDelete.value = false
    await router.push(returnTo.value)
  } catch (err) {
    confirmDelete.value = false
    formError.value = errorMessage(err)
  } finally {
    deleting.value = false
  }
}

/** The session as the form has it now, for the calendar export and the share links. */
const current = computed<IcsSession>(() => ({
  id: sessionId.value ?? undefined,
  game_name: games.value.find((g) => g.id === form.game_id)?.name ?? '',
  played_on: form.played_on,
  duration_minutes: Number(form.duration_minutes),
  notes: form.notes.trim() || null,
  players: memberOptions.value.filter((m) => form.member_ids.includes(m.id)),
}))

function exportIcs() {
  downloadIcs(current.value)
}

function invalid(field: string) {
  return errors.value[field] ? 'true' : undefined
}
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h1>{{ sessionId !== null ? t('sessions.editTitle') : scheduled ? t('sessions.scheduleTitle') : t('sessions.newTitle') }}</h1>
      <!-- Save is outside the form, so form= ties it to it. -->
      <div v-if="!loading" class="actions">
        <button
          type="submit"
          form="session-form"
          class="icon-button"
          :aria-label="t('common.save')"
          :data-tooltip="t('common.save')"
          :aria-busy="saving"
          :disabled="saving"
        >💾</button>
        <RouterLink
          :to="returnTo"
          role="button"
          class="icon-button"
          :aria-label="t('common.cancel')"
          :data-tooltip="t('common.cancel')"
        >🚫</RouterLink>
      </div>
    </article>
  </header>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <form v-else id="session-form" class="game-form" novalidate @submit.prevent="save">
    <p v-if="formError" role="alert" class="error">{{ formError }}</p>

    <label>
      {{ t('sessions.fields.game') }} *
      <select v-model="form.game_id" :aria-invalid="invalid('game_id')">
        <option value="" disabled>{{ t('sessions.pickGame') }}</option>
        <option v-for="g in gameOptions" :key="g.id" :value="g.id">{{ g.name }}</option>
      </select>
      <small v-if="errors.game_id">{{ fieldMessage(errors.game_id) }}</small>
      <small v-else-if="gameOptions.length === 0">
        {{ t('sessions.noGames') }} <RouterLink to="/games/new">{{ t('games.add') }}</RouterLink>
      </small>
    </label>

    <div class="grid">
      <label>
        {{ t('sessions.fields.playedOn') }} *
        <input v-model="form.played_on" type="date" :aria-invalid="invalid('played_on')" />
        <small v-if="errors.played_on">{{ fieldMessage(errors.played_on) }}</small>
      </label>
      <label>
        {{ t('sessions.fields.durationMinutes') }} *
        <input
          v-model="form.duration_minutes"
          type="number"
          min="1"
          max="1440"
          step="1"
          :aria-invalid="invalid('duration_minutes')"
          :disabled="durationLocked"
          :aria-describedby="durationLocked ? 'duration-locked' : undefined"
          @input="durationTouched = true"
        />
        <small v-if="errors.duration_minutes">{{ fieldMessage(errors.duration_minutes) }}</small>
      </label>
    </div>

    <!-- Pico .grid: side by side from 768px, stacked on phones. -->
    <div class="grid">
      <fieldset :aria-invalid="invalid('member_ids')">
        <legend>{{ t('sessions.fields.players') }} *</legend>
        <!-- Pico dropdown: the chosen names when closed; a name filter and the checkboxes when open. -->
        <details class="dropdown player-picker">
          <summary :aria-invalid="invalid('member_ids')" :class="{ chosen: winnerOptions.length }">
            {{ winnerOptions.length ? winnerOptions.map((m) => m.name).join(', ') : t('sessions.pickPlayers') }}
          </summary>
          <ul>
            <li>
              <!-- Enter would submit the form. -->
              <input
                v-model="playerFilter"
                type="search"
                :placeholder="t('games.search')"
                :aria-label="t('games.search')"
                @keydown.enter.prevent
              />
            </li>
            <li v-for="m in filteredMembers" :key="m.id">
              <label>
                <input v-model="form.member_ids" type="checkbox" :value="m.id" />
                <ColorDot :color="m.color" />{{ m.name }}
                <span v-if="m.archived_at" class="badge muted">{{ t('members.archived') }}</span>
              </label>
            </li>
          </ul>
        </details>
        <small v-if="errors.member_ids" class="error">{{ fieldMessage(errors.member_ids) }}</small>
      </fieldset>

      <fieldset v-if="!scheduled" :aria-invalid="invalid('winner_ids')" aria-describedby="winners-help">
        <legend>{{ t('sessions.fields.winners') }}</legend>
        <label v-for="m in winnerOptions" :key="m.id">
          <input v-model="form.winner_ids" type="checkbox" :value="m.id" />
          <ColorDot :color="m.color" />{{ m.name }}
        </label>
        <small id="winners-help" :class="{ error: errors.winner_ids }">
          {{ errors.winner_ids ? fieldMessage(errors.winner_ids) : winnerOptions.length ? t('sessions.winnersHelp') : t('sessions.winnersPickPlayers') }}
        </small>
      </fieldset>
      <!-- A scheduled session has no winners yet: their place explains the locked duration. -->
      <p v-else-if="durationLocked" id="duration-locked" class="muted"><small>{{ t('sessions.durationLocked') }}</small></p>
    </div>

    <label>
      {{ t('sessions.fields.notes') }}
      <textarea v-model="form.notes" rows="3" maxlength="2000" :aria-invalid="invalid('notes')"></textarea>
      <small v-if="errors.notes">{{ fieldMessage(errors.notes) }}</small>
    </label>

    <!-- Calendar, share and delete; nothing left here for a new past session. -->
    <div v-if="scheduled || sessionId !== null" class="actions">
      <button v-if="scheduled" type="button" class="secondary outline" :disabled="form.game_id === ''" @click="exportIcs">
        📅 {{ t('sessions.addToCalendar') }}
      </button>
      <ShareMenu
        v-if="scheduled && form.game_id !== ''"
        :session="current"
        :game-link="games.find((g) => g.id === form.game_id)?.link"
        class="drop-up"
      />
      <button v-if="sessionId !== null" type="button" class="danger push-right" @click="confirmDelete = true">
        {{ t('common.delete') }}
      </button>
    </div>
  </form>

  <ConfirmDialog
    :open="confirmDelete"
    :title="t('sessions.deleteTitle')"
    :message="t('sessions.deleteMessage')"
    :confirm-label="t('common.delete')"
    :busy="deleting"
    @cancel="confirmDelete = false"
    @confirm="remove"
  />
</template>
