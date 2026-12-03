<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { type Locale, SUPPORTED_LOCALES, setLocale } from './i18n'

const { t, locale } = useI18n()

function onLocaleChange(event: Event) {
  setLocale((event.target as HTMLSelectElement).value as Locale)
}
</script>

<template>
  <header class="app-header container-fluid">
    <nav>
      <ul>
        <li>
          <RouterLink to="/" class="brand"><strong>{{ t('app.title') }}</strong></RouterLink>
        </li>
      </ul>
      <ul>
        <li>
          <select :value="locale" :aria-label="t('nav.language')" @change="onLocaleChange">
            <option v-for="code in SUPPORTED_LOCALES" :key="code" :value="code">
              {{ t(`languages.${code}`) }}
            </option>
          </select>
        </li>
      </ul>
    </nav>
  </header>
  <main class="container">
    <RouterView />
  </main>
</template>
