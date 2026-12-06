<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, type AdminSettings } from '../api'
import { useErrorMessages } from '../errors'

const { t } = useI18n()
const { errorMessage, fieldMessage } = useErrorMessages()

const form = ref<AdminSettings>({ bgg_enabled: false, bgg_api_key: '', flaresolverr_url: '' })
const loading = ref(true)
const loadError = ref('')
const saving = ref(false)
const saveError = ref('')
const fieldErrors = ref<Record<string, string>>({})
/** Short-lived confirmation, shown in a card for NOTICE_MS. */
const notice = ref('')
const NOTICE_MS = 5000
let noticeTimer: ReturnType<typeof setTimeout> | undefined
function notify(message: string) {
  notice.value = message
  clearTimeout(noticeTimer)
  noticeTimer = setTimeout(() => (notice.value = ''), NOTICE_MS)
}
// Stops "Fetch games pictures" on leaving the page, so coming back cannot start a second loop.
let alive = true
onUnmounted(() => {
  alive = false
  clearTimeout(noticeTimer)
})

const progress = ref<{ done: number; total: number } | null>(null)
const fetchError = ref('')

onMounted(async () => {
  try {
    form.value = await api.getAdminSettings()
  } catch (err) {
    loadError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
})

/** Saves the settings; returns whether it worked. quiet skips the "saved" notice. */
async function save(quiet = false): Promise<boolean> {
  saving.value = true
  saveError.value = ''
  fieldErrors.value = {}
  try {
    form.value = await api.saveAdminSettings(form.value)
    if (!quiet) notify(t('admin.saved'))
    return true
  } catch (err) {
    if (err instanceof ApiError && err.code === 'validation_failed') fieldErrors.value = err.fields
    else saveError.value = errorMessage(err)
    return false
  } finally {
    saving.value = false
  }
}

/** Fetches the picture of every active game that has a link and no picture, one at a time. */
async function fetchPictures() {
  // The server reads the saved FlareSolverr URL, so save what is on screen first.
  if (!(await save(true))) return
  fetchError.value = ''
  let failed = 0
  let needsFlareSolverr = false
  try {
    const games = (await api.listGames()).filter((g) => g.link && !g.image)
    progress.value = { done: 0, total: games.length }
    for (const g of games) {
      if (!alive) return
      try {
        await api.fetchGameImage(g.id)
      } catch (err) {
        // Keep going: other websites may not need FlareSolverr.
        if (err instanceof ApiError && err.code === 'image_fetch_unavailable') needsFlareSolverr = true
        failed++
      }
      progress.value.done++
    }
    if (needsFlareSolverr) fetchError.value = t('errors.image_fetch_unavailable')
    notify(games.length
      ? t('admin.fetchDone', { ok: games.length - failed, failed })
      : t('admin.fetchNothing'))
  } catch (err) {
    fetchError.value = errorMessage(err)
  } finally {
    progress.value = null
  }
}
</script>

<template>
  <h1>{{ t('admin.title') }}</h1>

  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="loadError" role="alert">{{ loadError }}</p>
  <form v-else novalidate @submit.prevent="save()">
    <!-- Pico accordions: one per website pictures can be fetched from. -->
    <details class="site-settings">
      <summary>{{ t('admin.bggSection') }}</summary>
      <fieldset>
        <label>
          <input v-model="form.bgg_enabled" type="checkbox" role="switch" />
          {{ t('admin.bggEnabled') }}
        </label>
      </fieldset>
      <label class="half-width">
        {{ t('admin.bggApiKey') }}
        <input
          v-model="form.bgg_api_key"
          type="text"
          maxlength="200"
          autocomplete="off"
          spellcheck="false"
          :disabled="!form.bgg_enabled"
          :aria-invalid="fieldErrors.bgg_api_key ? 'true' : undefined"
        />
        <small v-if="fieldErrors.bgg_api_key">{{ fieldMessage(fieldErrors.bgg_api_key) }}</small>
      </label>
    </details>
    <details class="site-settings">
      <summary>{{ t('admin.zacatrusSection') }}</summary>
      <p class="muted">{{ t('admin.zacatrusNote') }}</p>
    </details>
    <hr />
    <label class="half-width">
      {{ t('admin.flareSolverrUrl') }}
      <input
        v-model="form.flaresolverr_url"
        type="url"
        maxlength="200"
        placeholder="http://192.168.1.3:8191"
        autocomplete="off"
        spellcheck="false"
        aria-describedby="flaresolverr-help"
        :aria-invalid="fieldErrors.flaresolverr_url ? 'true' : undefined"
      />
      <small v-if="fieldErrors.flaresolverr_url">{{ fieldMessage(fieldErrors.flaresolverr_url) }}</small>
      <small id="flaresolverr-help">{{ t('admin.flareSolverrHelp') }}</small>
    </label>
    <button type="button" class="secondary" :aria-busy="!!progress" :disabled="!!progress" @click="fetchPictures">
      {{ t('admin.fetchPictures') }}
    </button>
    <p v-if="fetchError" role="alert">{{ fetchError }}</p>
    <!-- The live region stays in the page so screen readers announce each new notice. -->
    <div role="status">
      <Transition name="fade">
        <article v-if="notice" class="notice">{{ notice }}</article>
      </Transition>
    </div>
    <p v-if="saveError" role="alert">{{ saveError }}</p>
    <button type="submit" :aria-busy="saving" :disabled="saving">{{ t('common.save') }}</button>
  </form>

  <div v-if="progress" class="fetch-progress" role="status">
    <label>
      {{ t('admin.fetching', { done: progress.done, total: progress.total }) }}
      <progress :value="progress.done" :max="progress.total || 1"></progress>
    </label>
  </div>
</template>
