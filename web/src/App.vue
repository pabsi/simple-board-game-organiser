<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppToolbar from './components/AppToolbar.vue'

const { t } = useI18n()
const route = useRoute()

/** Section links stay highlighted on their sub-pages (e.g. /games/42). */
function inSection(path: string) {
  return path === '/' ? route.path === '/' : route.path === path || route.path.startsWith(`${path}/`)
}
</script>

<template>
  <AppToolbar />
  <main v-if="route.meta.bare" class="container bare">
    <RouterView />
  </main>
  <div v-else class="app-shell">
    <aside class="app-nav">
      <nav>
        <ul>
          <li>
            <RouterLink to="/" class="brand"><img src="/logo.png" :alt="t('app.title')" width="256" height="256" /></RouterLink>
          </li>
        </ul>
        <ul class="nav-links">
          <li v-for="link in [
            { to: '/', label: 'nav.home' },
            { to: '/games', label: 'nav.games' },
            { to: '/sessions', label: 'nav.sessions' },
            { to: '/scoreboards', label: 'nav.scoreboards' },
            { to: '/players', label: 'nav.players' },
          ]" :key="link.to">
            <RouterLink :to="link.to" role="button" :class="{ current: inSection(link.to) }" :aria-current="inSection(link.to) ? 'page' : undefined">
              {{ t(link.label) }}
            </RouterLink>
          </li>
        </ul>
      </nav>
    </aside>
    <main class="app-main">
      <RouterView />
    </main>
  </div>
</template>
