<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { type Locale, SUPPORTED_LOCALES, setLocale } from '../i18n'

const { t, locale } = useI18n()
</script>

<template>
  <select
    class="language-select"
    :value="locale"
    :aria-label="t('nav.language')"
    @change="setLocale(($event.target as HTMLSelectElement).value as Locale)"
  >
    <option v-for="code in SUPPORTED_LOCALES" :key="code" :value="code">
      {{ t(`languages.${code}`) }}
    </option>
  </select>
</template>
