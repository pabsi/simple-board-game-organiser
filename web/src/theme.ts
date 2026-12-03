import { ref } from 'vue'

export type Theme = 'light' | 'dark'
const STORAGE_KEY = 'theme'

/** Stored choice, else the system preference. Pico CSS reads data-theme on <html>. */
export const theme = ref<Theme>(
  localStorage.getItem(STORAGE_KEY) === 'dark' ||
    (localStorage.getItem(STORAGE_KEY) === null && matchMedia('(prefers-color-scheme: dark)').matches)
    ? 'dark'
    : 'light',
)
document.documentElement.dataset.theme = theme.value

export function toggleTheme(): void {
  theme.value = theme.value === 'dark' ? 'light' : 'dark'
  localStorage.setItem(STORAGE_KEY, theme.value)
  document.documentElement.dataset.theme = theme.value
}
