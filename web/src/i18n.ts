import { createI18n } from 'vue-i18n'
import de from './locales/de.json'
import en from './locales/en.json'
import es from './locales/es.json'
import fr from './locales/fr.json'
import it from './locales/it.json'

export const SUPPORTED_LOCALES = ['en', 'es', 'it', 'fr', 'de'] as const
export type Locale = (typeof SUPPORTED_LOCALES)[number]

const STORAGE_KEY = 'locale'

function isLocale(value: unknown): value is Locale {
  return SUPPORTED_LOCALES.includes(value as Locale)
}

/** Stored choice, then browser languages, then English. */
function detectLocale(): Locale {
  const stored = localStorage.getItem(STORAGE_KEY)
  if (isLocale(stored)) return stored

  for (const tag of navigator.languages ?? [navigator.language]) {
    const base = tag.split('-')[0]
    if (isLocale(base)) return base
  }
  return 'en'
}

type MessageSchema = typeof en

const dateFormats = {
  short: { year: 'numeric', month: 'short', day: 'numeric' },
  long: { year: 'numeric', month: 'long', day: 'numeric', weekday: 'long' },
} as const

export const i18n = createI18n<[MessageSchema], Locale, false>({
  legacy: false,
  locale: detectLocale(),
  fallbackLocale: 'en',
  messages: { en, es, it, fr, de },
  // Dates are formatted with Intl for the active locale (PLAN.md §7).
  datetimeFormats: { en: dateFormats, es: dateFormats, it: dateFormats, fr: dateFormats, de: dateFormats },
  // French uses the singular for 0 ("0 partie jouée"); the default rule picks the plural.
  pluralRules: { fr: (n, choices) => (choices === 2 ? (n <= 1 ? 0 : 1) : Math.min(n, choices - 1)) },
})

export function setLocale(locale: Locale): void {
  i18n.global.locale.value = locale
  localStorage.setItem(STORAGE_KEY, locale)
  document.documentElement.lang = locale
  document.title = i18n.global.t('app.title')
}
