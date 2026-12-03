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
      <span aria-hidden="true">{{ theme === 'dark' ? '☀' : '☾' }}</span>
    </button>
  </div>
</template>
