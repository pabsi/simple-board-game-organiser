<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { api, ApiError } from '../api'
import ColorDot from '../components/ColorDot.vue'
import LanguageSelect from '../components/LanguageSelect.vue'
import { nextColor } from '../colors'
import { useErrorMessages } from '../errors'
import { setupCompleted } from '../setup'

interface Row {
  key: number
  name: string
  color: string
}

const { t } = useI18n()
const router = useRouter()
const { errorMessage, fieldMessage } = useErrorMessages()

let nextKey = 0
const rows = ref<Row[]>([{ key: nextKey++, name: '', color: nextColor([]) }])
const step = ref<1 | 2>(1)
const fieldErrors = ref<Record<string, string>>({})
const formError = ref('')
const saving = ref(false)

function addRow() {
  rows.value.push({ key: nextKey++, name: '', color: nextColor(rows.value.map((r) => r.color)) })
  nextTick(() => document.querySelector<HTMLInputElement>(`#member-name-${rows.value.length - 1}`)?.focus())
}

function removeRow(index: number) {
  rows.value.splice(index, 1)
  fieldErrors.value = {}
}

/** Same rules as the API, so most mistakes are caught before submitting. */
function validate(): boolean {
  const errors: Record<string, string> = {}
  const seen = new Set<string>()
  rows.value.forEach((row, i) => {
    const name = row.name.trim()
    const key = name.toLowerCase()
    if (!name) errors[`members.${i}.name`] = 'required'
    else if ([...name].length > 50) errors[`members.${i}.name`] = 'too_long'
    else if (seen.has(key)) errors[`members.${i}.name`] = 'duplicate'
    seen.add(key)
  })
  fieldErrors.value = errors
  return Object.keys(errors).length === 0
}

function next() {
  formError.value = ''
  if (validate()) step.value = 2
}

const members = computed(() => rows.value.map((r) => ({ name: r.name.trim(), color: r.color })))

async function finish() {
  saving.value = true
  formError.value = ''
  try {
    await api.completeSetup(members.value)
    setupCompleted.value = true
    await router.replace({ name: 'home' })
  } catch (err) {
    if (err instanceof ApiError && err.code === 'validation_failed') {
      fieldErrors.value = err.fields
      step.value = 1
    } else if (err instanceof ApiError && err.code === 'setup_already_completed') {
      setupCompleted.value = true
      await router.replace({ name: 'home' })
    } else {
      formError.value = errorMessage(err)
    }
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <header class="form-row">
    <hgroup class="grow">
      <h1>{{ t('setup.title') }}</h1>
      <p>{{ t('setup.step', { step, total: 2 }) }}</p>
    </hgroup>
    <LanguageSelect />
  </header>

  <article v-if="step === 1">
    <header>
      <strong>{{ t('setup.membersHeading') }}</strong>
      <p class="muted">{{ t('setup.membersIntro') }}</p>
    </header>

    <form @submit.prevent="next" novalidate>
      <div v-for="(row, i) in rows" :key="row.key" class="form-row">
        <label class="grow">
          {{ t('members.name') }}
          <input
            :id="`member-name-${i}`"
            v-model="row.name"
            type="text"
            maxlength="50"
            autocomplete="off"
            :aria-invalid="fieldErrors[`members.${i}.name`] ? 'true' : undefined"
            :aria-describedby="fieldErrors[`members.${i}.name`] ? `member-name-${i}-error` : undefined"
          />
          <small v-if="fieldErrors[`members.${i}.name`]" :id="`member-name-${i}-error`">
            {{ fieldMessage(fieldErrors[`members.${i}.name`]) }}
          </small>
        </label>
        <label>
          {{ t('members.color') }}
          <input v-model="row.color" type="color" />
        </label>
        <div v-if="rows.length > 1" class="button-cell">
          <button type="button" class="secondary outline" @click="removeRow(i)">
            {{ t('common.remove') }}
          </button>
        </div>
      </div>

      <div class="actions">
        <button type="button" class="secondary" @click="addRow">{{ t('setup.addMember') }}</button>
        <button type="submit">{{ t('common.next') }}</button>
      </div>
    </form>
  </article>

  <article v-else>
    <header>
      <strong>{{ t('setup.confirmHeading') }}</strong>
      <p class="muted">{{ t('setup.confirmIntro') }}</p>
    </header>
    <ul>
      <li v-for="m in members" :key="m.name"><ColorDot :color="m.color" />{{ m.name }}</li>
    </ul>
    <p v-if="formError" role="alert" class="error">{{ formError }}</p>
    <footer class="actions">
      <button type="button" class="secondary" :disabled="saving" @click="step = 1">{{ t('common.back') }}</button>
      <button type="button" :aria-busy="saving" :disabled="saving" @click="finish">{{ t('setup.finish') }}</button>
    </footer>
  </article>
</template>
