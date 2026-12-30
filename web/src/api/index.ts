import { request } from './client'
import type {
  AdminSettings,
  AdminStatus,
  Game,
  GameInput,
  GameRatings,
  GameListQuery,
  Member,
  Score,
  MemberInput,
  MemberPatch,
  Session,
  SessionInput,
  SessionListQuery,
  Stats,
} from './types'

export { ApiError } from './client'
export * from './types'

function queryString(params: Record<string, string | number | boolean | string[] | undefined>): string {
  const qs = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) {
    for (const item of Array.isArray(v) ? v : [v]) {
      if (item !== undefined && item !== '') qs.append(k, String(item))
    }
  }
  const s = qs.toString()
  return s ? `?${s}` : ''
}

export const api = {
  setupStatus: () => request<{ completed: boolean; admin_password_from_env: boolean }>('GET', '/api/setup/status'),
  /** adminPassword is ignored when the server's ADMIN_PASSWORD is set. */
  completeSetup: (members: MemberInput[], adminPassword: string) =>
    request<{ completed: boolean; members: Member[] }>('POST', '/api/setup', { members, admin_password: adminPassword }),

  adminStatus: () => request<AdminStatus>('GET', '/api/admin/status'),
  adminLogin: (password: string) => request<void>('POST', '/api/admin/login', { password }),
  adminLogout: () => request<void>('POST', '/api/admin/logout'),
  /** currentPassword is only checked once a password exists. */
  changeAdminPassword: (currentPassword: string, newPassword: string) =>
    request<void>('PUT', '/api/admin/password', { current_password: currentPassword, new_password: newPassword }),
  getAdminSettings: () => request<AdminSettings>('GET', '/api/admin/settings'),
  saveAdminSettings: (settings: AdminSettings) => request<AdminSettings>('PUT', '/api/admin/settings', settings),
  /** Downloaded by the browser itself: a link to it saves the file. */
  backupUrl: '/api/admin/backup',
  restoreBackup: (file: File) => request<void>('POST', '/api/admin/restore', file),

  listMembers: (archived?: boolean) => request<Member[]>('GET', `/api/members${queryString({ archived })}`),
  createMember: (input: MemberInput) => request<Member>('POST', '/api/members', input),
  updateMember: (id: number, patch: MemberPatch) => request<Member>('PATCH', `/api/members/${id}`, patch),
  deleteMember: (id: number) => request<void>('DELETE', `/api/members/${id}`),

  listGames: (query: GameListQuery = {}) => request<Game[]>('GET', `/api/games${queryString({ ...query })}`),
  getGame: (id: number) => request<Game>('GET', `/api/games/${id}`),
  createGame: (input: GameInput) => request<Game>('POST', '/api/games', input),
  updateGame: (id: number, input: GameInput) => request<Game>('PATCH', `/api/games/${id}`, input),
  deleteGame: (id: number) => request<void>('DELETE', `/api/games/${id}`),
  fetchGameImage: (id: number) => request<{ image: string }>('POST', `/api/games/${id}/fetch-image`),
  downloadGameImage: (id: number) => request<{ image: string }>('POST', `/api/games/${id}/download-image`),
  listGameLabels: (q = '') => request<string[]>('GET', `/api/game-labels${queryString({ q })}`),

  listSessions: (query: SessionListQuery = {}) =>
    request<Session[]>('GET', `/api/sessions${queryString({ ...query })}`),
  getSession: (id: number) => request<Session>('GET', `/api/sessions/${id}`),
  createSession: (input: SessionInput) => request<Session>('POST', '/api/sessions', input),
  updateSession: (id: number, input: SessionInput) => request<Session>('PATCH', `/api/sessions/${id}`, input),
  deleteSession: (id: number) => request<void>('DELETE', `/api/sessions/${id}`),

  getStats: () => request<Stats>('GET', '/api/stats'),
  getScoreboard: () => request<Score[]>('GET', '/api/scoreboard'),

  getGameRatings: (gameId: number) => request<GameRatings>('GET', `/api/games/${gameId}/ratings`),
  rateGame: (gameId: number, memberId: number, stars: number) =>
    request<GameRatings>('PUT', `/api/games/${gameId}/ratings/${memberId}`, { stars }),
  deleteRating: (gameId: number, memberId: number) =>
    request<GameRatings>('DELETE', `/api/games/${gameId}/ratings/${memberId}`),
}
