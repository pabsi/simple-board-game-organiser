import { createRouter, createWebHistory } from 'vue-router'
import { ensureAdminStatus, ensureSetupStatus } from '../setup'
import HomeView from '../views/HomeView.vue'

declare module 'vue-router' {
  interface RouteMeta {
    /** Render without the app navigation (setup wizard). */
    bare?: boolean
    /** Only for a logged-in admin: others are sent to the Admin page to log in. */
    admin?: boolean
  }
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'home', component: HomeView },
    { path: '/setup', name: 'setup', component: () => import('../views/SetupView.vue'), meta: { bare: true } },
    { path: '/games', name: 'games', component: () => import('../views/GamesView.vue') },
    { path: '/games/new', name: 'game-new', component: () => import('../views/GameFormView.vue'), meta: { admin: true } },
    { path: '/games/:id(\\d+)', name: 'game', component: () => import('../views/GameDetailView.vue'), props: true },
    {
      path: '/games/:id(\\d+)/edit',
      name: 'game-edit',
      component: () => import('../views/GameFormView.vue'),
      props: true,
      meta: { admin: true },
    },
    { path: '/sessions', name: 'sessions', component: () => import('../views/SessionsView.vue') },
    { path: '/sessions/new', name: 'session-new', component: () => import('../views/SessionFormView.vue'), meta: { admin: true } },
    {
      path: '/sessions/:id(\\d+)/edit',
      name: 'session-edit',
      component: () => import('../views/SessionFormView.vue'),
      props: true,
      meta: { admin: true },
    },
    { path: '/scoreboards', name: 'scoreboards', component: () => import('../views/ScoreboardView.vue') },
    { path: '/admin', name: 'admin', component: () => import('../views/AdminView.vue') },
    { path: '/settings', redirect: '/admin' }, // old bookmarks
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
  // Loaded on every page (once), as the views hide their write actions from non-admins.
  const admin = await ensureAdminStatus().catch(() => false)
  if (to.meta.admin && !admin) return { name: 'admin' }
  return true
})
