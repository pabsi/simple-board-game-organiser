import { ref } from 'vue'
import { api } from './api'

/** Whether the setup wizard has been completed; null until first loaded. */
export const setupCompleted = ref<boolean | null>(null)

/** Loads the setup status once and caches it. */
export async function ensureSetupStatus(): Promise<boolean> {
  if (setupCompleted.value === null) {
    setupCompleted.value = (await api.setupStatus()).completed
  }
  return setupCompleted.value
}

/** Whether this browser holds an admin session; writes are hidden without one. Refreshed by the Admin page. */
// shortcut: cached per page load, so a session that expires (24 h) keeps showing the buttons until reload; writes then fail with "log in as admin first".
export const isAdmin = ref<boolean | null>(null)

/** Loads the admin status once and caches it. */
export async function ensureAdminStatus(): Promise<boolean> {
  if (isAdmin.value === null) {
    isAdmin.value = (await api.adminStatus()).logged_in
  }
  return isAdmin.value
}
