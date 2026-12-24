<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { api, ApiError } from '../api'
import { useErrorMessages } from '../errors'

/** needsCurrent: a password exists, so the current one is asked for too. */
const props = defineProps<{ needsCurrent: boolean }>()
const emit = defineEmits<{ changed: [] }>()
const { t } = useI18n()
const { errorMessage, fieldMessage } = useErrorMessages()

const dialog = ref<HTMLDialogElement>()
const current = ref('')
const next = ref('')
const confirm = ref('')
const fieldErrors = ref<Record<string, string>>({})
const formError = ref('')
const saving = ref(false)

function open() {
  current.value = next.value = confirm.value = ''
  fieldErrors.value = {}
  formError.value = ''
  dialog.value?.showModal()
}
defineExpose({ open })

async function submit() {
  formError.value = ''
  fieldErrors.value = {}
  if (!next.value) fieldErrors.value.new_password = 'required'
  else if (next.value !== confirm.value) fieldErrors.value.confirm = 'mismatch'
  if (Object.keys(fieldErrors.value).length) return
  saving.value = true
  try {
    await api.changeAdminPassword(props.needsCurrent ? current.value : '', next.value)
    dialog.value?.close()
    emit('changed')
  } catch (err) {
    if (err instanceof ApiError && err.code === 'validation_failed') fieldErrors.value = err.fields
    else formError.value = errorMessage(err)
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <!-- Native <dialog>: focus trap and Escape to close come for free. -->
  <dialog ref="dialog" aria-labelledby="admin-password-title">
    <article>
      <header>
        <strong id="admin-password-title">{{ t('admin.changePassword') }}</strong>
      </header>
      <form id="admin-password" novalidate @submit.prevent="submit">
        <label v-if="needsCurrent">
          {{ t('admin.currentPassword') }}
          <input
            v-model="current"
            type="password"
            autocomplete="current-password"
            :aria-invalid="fieldErrors.current_password ? 'true' : undefined"
          />
          <small v-if="fieldErrors.current_password">{{ fieldMessage(fieldErrors.current_password) }}</small>
        </label>
        <label>
          {{ t('admin.newPassword') }}
          <input
            v-model="next"
            type="password"
            maxlength="200"
            autocomplete="new-password"
            :aria-invalid="fieldErrors.new_password ? 'true' : undefined"
          />
          <small v-if="fieldErrors.new_password">{{ fieldMessage(fieldErrors.new_password) }}</small>
        </label>
        <label>
          {{ t('admin.confirmPassword') }}
          <input
            v-model="confirm"
            type="password"
            maxlength="200"
            autocomplete="new-password"
            :aria-invalid="fieldErrors.confirm ? 'true' : undefined"
          />
          <small v-if="fieldErrors.confirm">{{ fieldMessage(fieldErrors.confirm) }}</small>
        </label>
        <p v-if="formError" role="alert">{{ formError }}</p>
      </form>
      <footer class="actions">
        <button type="button" class="secondary" :disabled="saving" @click="dialog?.close()">{{ t('common.cancel') }}</button>
        <button type="submit" form="admin-password" :aria-busy="saving" :disabled="saving">{{ t('common.save') }}</button>
      </footer>
    </article>
  </dialog>
</template>
