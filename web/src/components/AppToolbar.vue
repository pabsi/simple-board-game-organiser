<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { type Locale, SUPPORTED_LOCALES, setLocale } from '../i18n'
import { theme, toggleTheme } from '../theme'

const { t, locale } = useI18n()
/** Each language named in itself, so it is recognisable whatever the current language. */
const LANGUAGES: Record<Locale, { flag: string; name: string }> = {
  en: { flag: '🇬🇧', name: 'English' },
  es: { flag: '🇪🇸', name: 'Español' },
  it: { flag: '🇮🇹', name: 'Italiano' },
  fr: { flag: '🇫🇷', name: 'Français' },
  de: { flag: '🇩🇪', name: 'Deutsch' },
}
const dialog = ref<HTMLDialogElement>()

function choose(code: Locale) {
  setLocale(code)
  dialog.value?.close()
}
</script>

<template>
  <div class="app-toolbar">
    <button
      type="button"
      class="language-toggle"
      aria-haspopup="dialog"
      :aria-label="t('nav.language')"
      :title="t('nav.language')"
      @click="dialog?.showModal()"
    >
      <svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <circle cx="12" cy="12" r="10" />
        <path d="M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20" />
      </svg>
    </button>
    <button
      type="button"
      class="theme-toggle"
      :aria-label="theme === 'dark' ? t('theme.toLight') : t('theme.toDark')"
      :title="theme === 'dark' ? t('theme.toLight') : t('theme.toDark')"
      @click="toggleTheme"
    >
      <!-- SVG, not ☀/☾ text: Windows draws those as large colour emoji. -->
      <svg v-if="theme === 'dark'" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
        <circle cx="12" cy="12" r="4" />
        <path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
      </svg>
      <svg v-else aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="currentColor">
        <path d="M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8z" />
      </svg>
    </button>
  </div>
  <!-- Native <dialog>: focus trap and Escape for free; a click on the backdrop closes it. -->
  <dialog ref="dialog" class="language-dialog" aria-labelledby="language-dialog-title" @click.self="dialog?.close()">
    <article>
      <header>
        <button type="button" rel="prev" :aria-label="t('common.close')" @click="dialog?.close()"></button>
        <strong id="language-dialog-title">{{ t('nav.language') }}</strong>
      </header>
      <ul>
        <li v-for="code in SUPPORTED_LOCALES" :key="code">
          <button type="button" :aria-current="locale === code ? 'true' : undefined" @click="choose(code)">
            <span class="language-flag" aria-hidden="true">{{ LANGUAGES[code].flag }}</span>
            <span :lang="code">{{ LANGUAGES[code].name }}</span>
          </button>
        </li>
      </ul>
    </article>
  </dialog>
</template>
