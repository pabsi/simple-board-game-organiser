<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppToolbar from './components/AppToolbar.vue'
import GamePicker from './components/GamePicker.vue'

const { t } = useI18n()
const route = useRoute()

</script>

<template>
  <AppToolbar />
  <main v-if="route.meta.bare" class="container bare">
    <RouterView :key="route.path" />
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
          <!-- Games, Sessions and Scoreboards are reached from the home page; Players from the toolbar. -->
          <GamePicker />
          <li>
            <RouterLink to="/sessions/new?scheduled=1" role="button">{{ t('home.scheduleSession') }}</RouterLink>
          </li>
        </ul>
      </nav>
    </aside>
    <main class="app-main">
      <!-- Keyed by path: a page opened for another id (e.g. /games/3 → /games/7) loads afresh; query changes keep it. -->
      <RouterView :key="route.path" />
    </main>
  </div>
</template>
