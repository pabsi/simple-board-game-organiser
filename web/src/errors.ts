import { useI18n } from 'vue-i18n'
import { ApiError } from './api'

/** Translates API errors into user-facing messages. */
export function useErrorMessages() {
  const { t, te } = useI18n()

  /** Message for the error as a whole. */
  function errorMessage(err: unknown): string {
    if (err instanceof ApiError && te(`errors.${err.code}`)) return t(`errors.${err.code}`)
    return t('errors.unknown')
  }

  /** Message for a field error code such as "required" or "duplicate". */
  function fieldMessage(code: string | undefined): string {
    if (!code) return ''
    return te(`fieldErrors.${code}`) ? t(`fieldErrors.${code}`) : t('fieldErrors.invalid')
  }

  return { errorMessage, fieldMessage }
}
