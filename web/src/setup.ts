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
