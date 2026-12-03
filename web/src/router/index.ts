import { createRouter, createWebHistory } from 'vue-router'
import { ensureSetupStatus } from '../setup'
import HomeView from '../views/HomeView.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** Render without the app navigation (setup wizard). */
    bare?: boolean
  }
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: HomeView },
    { path: '/setup', name: 'setup', component: () => import('../views/SetupView.vue'), meta: { bare: true } },
    { path: '/settings', name: 'settings', component: () => import('../views/SettingsView.vue') },
    { path: '/:pathMatch(.*)*', name: 'not-found', component: () => import('../views/NotFoundView.vue') },
  ],
})

// R1: until setup is complete every route goes to /setup; afterwards /setup is closed.
router.beforeEach(async (to) => {
  let completed: boolean
  try {
    completed = await ensureSetupStatus()
  } catch {
    return true // server unreachable: let the page render and show its own error
  }
  if (!completed && to.name !== 'setup') return { name: 'setup' }
  if (completed && to.name === 'setup') return { name: 'home' }
  return true
})
