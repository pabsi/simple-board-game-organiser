<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import LanguageSelect from './components/LanguageSelect.vue'

const { t } = useI18n()
const route = useRoute()
</script>

<template>
  <main v-if="route.meta.bare" class="container bare">
    <RouterView />
  </main>
  <div v-else class="app-shell">
    <aside class="app-nav">
      <nav>
        <ul>
          <li>
            <RouterLink to="/" class="brand"><strong>{{ t('app.title') }}</strong></RouterLink>
          </li>
        </ul>
        <ul class="nav-links">
          <li><RouterLink to="/">{{ t('nav.home') }}</RouterLink></li>
          <li><RouterLink to="/settings">{{ t('nav.settings') }}</RouterLink></li>
        </ul>
        <ul class="nav-language">
          <li><LanguageSelect /></li>
        </ul>
      </nav>
    </aside>
    <main class="app-main">
      <RouterView />
    </main>
  </div>
</template>
