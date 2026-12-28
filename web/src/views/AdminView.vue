<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError, type AdminSettings, type AdminStatus } from '../api'
import AdminPasswordDialog from '../components/AdminPasswordDialog.vue'
import AdminPlayers from '../components/AdminPlayers.vue'
import { useErrorMessages } from '../errors'
import { isAdmin } from '../setup'

const { t } = useI18n()
const { errorMessage, fieldMessage } = useErrorMessages()

const form = ref<AdminSettings>({
  bgg_enabled: false,
  bgg_api_key: '',
  flaresolverr_url: '',
  zacatrus_fetch_metadata: true,
  bga_fetch_metadata: true,
})
const status = ref<AdminStatus | null>(null)
const loginPassword = ref('')
const loginError = ref('')
const loggingIn = ref(false)
const passwordDialog = ref<InstanceType<typeof AdminPasswordDialog>>()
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

/** The settings are only readable once logged in. */
async function load() {
  loading.value = true
  loadError.value = ''
  try {
    status.value = await api.adminStatus()
    isAdmin.value = status.value.logged_in
    if (status.value.logged_in) form.value = await api.getAdminSettings()
  } catch (err) {
    loadError.value = errorMessage(err)
  } finally {
    loading.value = false
  }
}
onMounted(load)

async function logout() {
  loadError.value = ''
  try {
    await api.adminLogout()
    await load()
  } catch (err) {
    loadError.value = errorMessage(err)
  }
}

async function login() {
  loggingIn.value = true
  loginError.value = ''
  try {
    await api.adminLogin(loginPassword.value)
    loginPassword.value = ''
    await load()
  } catch (err) {
    loginError.value = errorMessage(err)
  } finally {
    loggingIn.value = false
  }
}

async function onPasswordChanged() {
  await load() // the server logged this browser in
  notify(t('admin.passwordChanged'))
}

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

/** Fetches the picture of every active game that has a link or online game link and no picture, one at a time. */
async function fetchPictures() {
  // The server reads the saved FlareSolverr URL, so save what is on screen first.
  if (!(await save(true))) return
  fetchError.value = ''
  let failed = 0
  let skipped = 0
  let needsFlareSolverr = false
  try {
    const games = (await api.listGames()).filter((g) => (g.link || g.online_game_url) && !g.image)
    progress.value = { done: 0, total: games.length }
    for (const g of games) {
      if (!alive) return
      try {
        await api.fetchGameImage(g.id)
      } catch (err) {
        // Keep going: other websites may not need FlareSolverr. Websites turned off are not failures.
        if (err instanceof ApiError && err.code === 'fetch_disabled') skipped++
        else {
          if (err instanceof ApiError && err.code === 'image_fetch_unavailable') needsFlareSolverr = true
          failed++
        }
      }
      progress.value.done++
    }
    if (needsFlareSolverr) fetchError.value = t('errors.image_fetch_unavailable')
    notify(games.length
      ? t('admin.fetchDone', { ok: games.length - failed - skipped, failed })
      : t('admin.fetchNothing'))
  } catch (err) {
    fetchError.value = errorMessage(err)
  } finally {
    progress.value = null
  }
}
</script>

<template>
  <header class="page-header">
    <article class="title-card">
      <h1>{{ t('admin.title') }}</h1>
      <!-- Shown once logged in. Save is outside the form, so form= ties it to it. -->
      <div v-if="status?.logged_in" class="actions">
        <button
          type="button"
          class="icon-button"
          :aria-label="t('admin.logout')"
          :data-tooltip="t('admin.logout')"
          data-placement="bottom"
          @click="logout"
        >👋</button>
        <!-- aria-disabled, not disabled: Pico turns off hover on disabled buttons, which hides the tooltip. -->
        <button
          type="button"
          class="icon-button"
          :aria-label="t('admin.changePassword')"
          :data-tooltip="status.from_env ? t('admin.passwordFromEnv') : t('admin.changePassword')"
          data-placement="bottom"
          :aria-disabled="status.from_env ? 'true' : undefined"
          @click="status.from_env || passwordDialog?.open()"
        >🔑</button>
        <button
          type="submit"
          form="admin-form"
          class="icon-button"
          :aria-label="t('common.save')"
          :data-tooltip="t('common.save')"
          data-placement="bottom"
          :aria-busy="saving"
          :disabled="saving"
        >💾</button>
      </div>
    </article>
  </header>

  <p v-if="loading" aria-busy="true">{{ t('common.loading') }}</p>
  <p v-else-if="loadError" role="alert">{{ loadError }}</p>
  <article v-else-if="!status?.password_set" class="danger-banner">
    <strong>{{ t('admin.passwordMissing') }}</strong>
    <button type="button" class="secondary" @click="passwordDialog?.open()">{{ t('admin.changeNow') }}</button>
  </article>
  <article v-else-if="!status.logged_in">
    <form class="form-row" novalidate @submit.prevent="login">
      <label class="grow">
        {{ t('admin.password') }}
        <input
          v-model="loginPassword"
          type="password"
          autocomplete="current-password"
          autofocus
          :aria-invalid="loginError ? 'true' : undefined"
        />
        <small v-if="loginError">{{ loginError }}</small>
      </label>
      <div class="button-cell">
        <button type="submit" :aria-busy="loggingIn" :disabled="loggingIn">{{ t('admin.login') }}</button>
      </div>
    </form>
  </article>
  <template v-else>
    <AdminPlayers />
    <form id="admin-form" novalidate @submit.prevent="save()">
      <header class="page-header">
        <article class="title-card">
          <h2>{{ t('admin.sources') }}</h2>
        </article>
      </header>
      <!-- Pico accordions: one per website pictures can be fetched from. -->
      <details class="accordion">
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
      <details class="accordion">
        <summary>{{ t('admin.zacatrusSection') }}</summary>
        <fieldset>
          <label>
            <input v-model="form.zacatrus_fetch_metadata" type="checkbox" role="switch" />
            {{ t('admin.fetchMetadata') }}
          </label>
        </fieldset>
        <p class="muted">{{ t('admin.zacatrusNote') }}</p>
      </details>
      <details class="accordion">
        <summary>{{ t('admin.bgaSection') }}</summary>
        <fieldset>
          <label>
            <input v-model="form.bga_fetch_metadata" type="checkbox" role="switch" />
            {{ t('admin.fetchMetadata') }}
          </label>
        </fieldset>
        <p class="muted">{{ t('admin.bgaNote') }}</p>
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
    </form>
  </template>
  <AdminPasswordDialog ref="passwordDialog" :needs-current="!!status?.password_set" @changed="onPasswordChanged" />

  <div v-if="progress" class="fetch-progress" role="status">
    <label>
      {{ t('admin.fetching', { done: progress.done, total: progress.total }) }}
      <progress :value="progress.done" :max="progress.total || 1"></progress>
    </label>
  </div>
</template>
