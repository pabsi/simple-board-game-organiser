<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { SUPPORTED_LOCALES, setLocale } from '../i18n'
import { theme, toggleTheme } from '../theme'

const { t, locale } = useI18n()
const FLAGS = { en: '/flags/gb.svg', es: '/flags/es.svg' }
</script>

<template>
  <div class="app-toolbar">
    <div role="group" :aria-label="t('nav.language')">
      <button
        v-for="code in SUPPORTED_LOCALES"
        :key="code"
        type="button"
        class="flag"
        :aria-pressed="locale === code"
        :aria-label="t(`languages.${code}`)"
        :title="t(`languages.${code}`)"
        @click="setLocale(code)"
      >
        <img :src="FLAGS[code]" alt="" width="28" height="20" />
      </button>
    </div>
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
</template>
