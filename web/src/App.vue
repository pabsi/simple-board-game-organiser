<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import AppToolbar from './components/AppToolbar.vue'
import GamePicker from './components/GamePicker.vue'
import { isAdmin } from './setup'

const { t } = useI18n()
const route = useRoute()
/** The menu below the logo on narrow screens; closed again on every navigation. */
const menuOpen = ref(false)
const version = import.meta.env.VITE_APP_VERSION || 'dev'
/** "1.4.0+3f2a1c9" was released as 1.4.0. */
const releaseTag = version === 'dev' ? '' : version.split('+')[0]
watch(() => route.fullPath, () => (menuOpen.value = false))
</script>

<template>
  <!-- The setup wizard has no sidebar: the toolbar sits top-right there. -->
  <AppToolbar v-if="route.meta.bare" />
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
        <!-- Narrow screens only: wide screens always show the menu. -->
        <button
          type="button"
          class="menu-toggle"
          aria-controls="app-menu"
          :aria-expanded="menuOpen"
          :aria-label="t('nav.menu')"
          :title="t('nav.menu')"
          @click="menuOpen = !menuOpen"
        >
          <svg aria-hidden="true" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round">
            <path class="icon-open" d="M4 6h16M4 12h16M4 18h16" />
            <path class="icon-close" d="M6 6l12 12M18 6L6 18" />
          </svg>
        </button>
        <div id="app-menu" class="app-menu" :class="{ open: menuOpen }">
          <div class="app-menu-inner">
            <ul class="nav-links">
              <!-- Games, Sessions and Scoreboards are reached from the home page; Players from the toolbar below. -->
              <GamePicker />
              <li v-if="isAdmin">
                <RouterLink to="/sessions/new?scheduled=1" role="button">{{ t('home.scheduleSession') }}</RouterLink>
              </li>
            </ul>
            <AppToolbar />
            <small class="app-version">
              <a
                v-if="releaseTag"
                :href="`https://github.com/pabsi/simple-board-game-organiser/releases/tag/${releaseTag}`"
                target="_blank"
                rel="noopener noreferrer"
              >{{ version }}</a>
              <template v-else>{{ version }}</template>
            </small>
          </div>
        </div>
      </nav>
    </aside>
    <main class="app-main">
      <!-- Keyed by path: a page opened for another id (e.g. /games/3 → /games/7) loads afresh; query changes keep it. -->
      <RouterView :key="route.path" />
    </main>
  </div>
</template>
