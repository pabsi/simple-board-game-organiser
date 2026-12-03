<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import LanguageSelect from './components/LanguageSelect.vue'

const { t } = useI18n()
const route = useRoute()

/** Section links stay highlighted on their sub-pages (e.g. /games/42). */
function inSection(path: string) {
  return path === '/' ? route.path === '/' : route.path === path || route.path.startsWith(`${path}/`)
}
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
          <li v-for="link in [
            { to: '/', label: 'nav.home' },
            { to: '/games', label: 'nav.games' },
            { to: '/sessions', label: 'nav.sessions' },
            { to: '/settings', label: 'nav.settings' },
          ]" :key="link.to">
            <RouterLink :to="link.to" :class="{ current: inSection(link.to) }" :aria-current="inSection(link.to) ? 'page' : undefined">
              {{ t(link.label) }}
            </RouterLink>
          </li>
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
