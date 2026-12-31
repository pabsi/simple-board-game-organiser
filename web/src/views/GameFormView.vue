<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { api, ApiError, type GameInput, type Member } from '../api'
import LabelsCombobox from '../components/LabelsCombobox.vue'
import { useErrorMessages } from '../errors'

const props = defineProps<{ id?: string }>()
const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { errorMessage, fieldMessage } = useErrorMessages()

const gameId = computed(() => (props.id ? Number(props.id) : null))
const loading = ref(gameId.value !== null)
const saving = ref(false)
const formError = ref('')
const errors = ref<Record<string, string>>({})
const members = ref<Member[]>([])
/** Active members, plus the current owner if archived: they keep the game but get no new ones. */
const owners = computed(() => members.value.filter((m) => !m.archived_at || m.id === form.owned_by))

const form = reactive({
  name: '',
  labels: [] as string[],
  min_players: '' as string | number,
  max_players: '' as string | number,
  est_minutes: '' as string | number,
  link: '',
  online_game_url: '',
  image: '',
  notes: '',
  owned_by: null as number | null,
})

// Fields folded in "Other data": open it when one of them has an error, so the message is seen.
const OTHER_FIELDS = ['owned_by', 'link', 'online_game_url', 'image', 'notes']
const otherOpen = ref(false)
watch(errors, (e) => {
  if (OTHER_FIELDS.some((f) => e[f])) otherOpen.value = true
})

const NUMBER_FIELDS = ['min_players', 'max_players', 'est_minutes'] as const

onMounted(async () => {
  try {
    members.value = await api.listMembers()
    if (gameId.value === null) return
    const g = await api.getGame(gameId.value)
    Object.assign(form, {
      name: g.name,
      labels: g.labels,
      min_players: g.min_players ?? '',
      max_players: g.max_players ?? '',
      est_minutes: g.est_minutes ?? '',
      link: g.link ?? '',
      online_game_url: g.online_game_url ?? '',
      image: g.image_source ?? '',
      notes: g.notes ?? '',
      owned_by: g.owned_by,
    })
  } catch (err) {
    formError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})

/** Converts the form to the API body; number inputs give '' when empty. */
function toInput(): GameInput | null {
  const fieldErrors: Record<string, string> = {}
  const input: GameInput = {
    name: form.name.trim(),
    labels: form.labels,
    link: form.link.trim() || null,
    online_game_url: form.online_game_url.trim() || null,
    image: form.image.trim() || null,
    notes: form.notes.trim() || null,
    owned_by: form.owned_by,
  }
  for (const f of NUMBER_FIELDS) {
    const raw = form[f]
    if (raw === '' || raw === null) {
      input[f] = null
    } else if (Number.isInteger(Number(raw))) {
      input[f] = Number(raw)
    } else {
      fieldErrors[f] = 'invalid'
    }
  }
  if (!input.name) fieldErrors.name = 'required'
  errors.value = fieldErrors
  return Object.keys(fieldErrors).length ? null : input
}

async function save() {
  formError.value = ''
  const input = toInput()
  if (!input) return
  saving.value = true
  try {
    const g = gameId.value === null ? await api.createGame(input) : await api.updateGame(gameId.value, input)
    // The detail page shows the "added" banner only when it comes from creating the game.
    await router.push({
      path: `/games/${g.id}`,
      query: route.query,
      state: { added: gameId.value === null, imageDownloadFailed: g.image_download_failed === true },
    })
  } catch (err) {
    if (err instanceof ApiError && err.code === 'validation_failed') {
      errors.value = err.fields
    } else if (err instanceof ApiError && err.code === 'game_name_taken') {
      errors.value = { name: 'taken' }
    } else {
      formError.value = errorMessage(err)
    }
  } finally {
    saving.value = false
  }
}

function invalid(field: string) {
  return errors.value[field] ? 'true' : undefined
}

/** Back keeps the previous page's filters; opened directly (new tab, bookmark) there is no app page to go back to. */
function cancel() {
  if (history.state?.back) router.back()
  else router.push({ path: gameId.value === null ? '/games' : `/games/${gameId.value}`, query: route.query })
}
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h1>{{ gameId === null ? t('games.newTitle') : t('games.editTitle') }}</h1>
      <!-- Save is outside the form, so form= ties it to it. -->
      <div v-if="!loading" class="actions">
        <button
          type="submit"
          form="game-form"
          class="icon-button"
          :aria-label="t('common.save')"
          :data-tooltip="t('common.save')"
          :aria-busy="saving"
          :disabled="saving"
        >💾</button>
        <button
          type="button"
          class="icon-button"
          :aria-label="t('common.cancel')"
          :data-tooltip="t('common.cancel')"
          @click="cancel"
        >🚫</button>
      </div>
    </article>
  </header>
  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <form v-else id="game-form" class="game-form" novalidate @submit.prevent="save">
    <p v-if="formError" role="alert" class="error">{{ formError }}</p>

    <label>
      {{ t('games.fields.name') }} *
      <input v-model="form.name" type="text" maxlength="100" required :aria-invalid="invalid('name')" aria-describedby="name-error" />
      <small v-if="errors.name" id="name-error">{{ errors.name === 'taken' ? t('errors.game_name_taken') : fieldMessage(errors.name) }}</small>
    </label>

    <label for="game-labels">{{ t('games.fields.labels') }}</label>
    <LabelsCombobox id="game-labels" v-model="form.labels" :invalid="!!errors.labels" describedby="labels-help" />
    <small id="labels-help">{{ errors.labels ? fieldMessage(errors.labels) : t('games.labelsHelp') }}</small>

    <div class="grid">
      <label>
        {{ t('games.fields.minPlayers') }}
        <input v-model="form.min_players" type="number" min="1" max="99" step="1" :aria-invalid="invalid('min_players')" />
        <small v-if="errors.min_players">{{ fieldMessage(errors.min_players) }}</small>
      </label>
      <label>
        {{ t('games.fields.maxPlayers') }}
        <input v-model="form.max_players" type="number" min="1" max="99" step="1" :aria-invalid="invalid('max_players')" />
        <small v-if="errors.max_players">{{ fieldMessage(errors.max_players) }}</small>
      </label>
      <label>
        {{ t('games.fields.estMinutes') }}
        <input v-model="form.est_minutes" type="number" min="1" max="1440" step="1" :aria-invalid="invalid('est_minutes')" />
        <small v-if="errors.est_minutes">{{ fieldMessage(errors.est_minutes) }}</small>
      </label>
    </div>

    <details class="accordion" :open="otherOpen" @toggle="otherOpen = ($event.target as HTMLDetailsElement).open">
      <summary>{{ t('games.otherData') }}</summary>
      <label>
        {{ t('games.fields.ownedBy') }}
        <select v-model="form.owned_by" :aria-invalid="invalid('owned_by')">
          <option :value="null">{{ t('games.ownedByMe') }}</option>
          <option v-for="m in owners" :key="m.id" :value="m.id">{{ m.name }}</option>
        </select>
        <small v-if="errors.owned_by">{{ fieldMessage(errors.owned_by) }}</small>
      </label>

      <label>
        {{ t('games.fields.link') }}
        <input
          v-model="form.link"
          type="url"
          maxlength="500"
          placeholder="https://boardgamegeek.com/boardgame/…, https://zacatrus.es/…"
          :aria-invalid="invalid('link')"
        />
        <small v-if="errors.link">{{ fieldMessage(errors.link) }}</small>
      </label>

      <label>
        {{ t('games.fields.onlineGameUrl') }}
        <input
          v-model="form.online_game_url"
          type="url"
          maxlength="500"
          placeholder="https://boardgamearena.com/gamepanel?game=…"
          :aria-invalid="invalid('online_game_url')"
        />
        <small v-if="errors.online_game_url">{{ fieldMessage(errors.online_game_url) }}</small>
      </label>

      <label>
        {{ t('games.fields.image') }}
        <input v-model="form.image" type="url" maxlength="500" placeholder="https://…" :aria-invalid="invalid('image')" />
        <small v-if="errors.image">{{ fieldMessage(errors.image) }}</small>
      </label>

      <label>
        {{ t('games.fields.notes') }}
        <textarea v-model="form.notes" rows="4" maxlength="2000" :aria-invalid="invalid('notes')"></textarea>
        <small v-if="errors.notes">{{ fieldMessage(errors.notes) }}</small>
      </label>
    </details>
  </form>
</template>
