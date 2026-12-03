export interface Member {
  id: number
  name: string
  color: string | null
  created_at: string
  archived_at: string | null
}

export interface MemberInput {
  name: string
  color?: string | null
}

export interface MemberPatch {
  name?: string
  color?: string | null
  archived?: boolean
}

export interface Game {
  id: number
  name: string
  type: string | null
  min_players: number | null
  max_players: number | null
  est_minutes: number | null
  year: number | null
  is_coop: boolean
  portable: boolean
  bgg_link: string | null
  notes: string | null
  created_at: string
  archived_at: string | null
  /** Number of play sessions; a game with sessions can be archived but not deleted (R3). */
  session_count: number
}

export interface GameInput {
  name?: string
  type?: string | null
  min_players?: number | null
  max_players?: number | null
  est_minutes?: number | null
  year?: number | null
  is_coop?: boolean
  portable?: boolean
  bgg_link?: string | null
  notes?: string | null
  archived?: boolean
}

export const GAME_SORTS = ['name', 'created', 'year', 'duration', 'players'] as const
export type GameSort = (typeof GAME_SORTS)[number]
export type SortOrder = 'asc' | 'desc'

export interface GameListQuery {
  q?: string
  type?: string
  portable?: boolean
  coop?: boolean
  /** Default: active only. */
  archived?: boolean | 'all'
  sort?: GameSort
  order?: SortOrder
}
