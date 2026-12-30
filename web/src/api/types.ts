export interface Member {
  id: number
  name: string
  color: string | null
  created_at: string
  archived_at: string | null
  family_member: boolean
}

export interface MemberInput {
  name: string
  color?: string | null
  family_member?: boolean
}

export interface MemberPatch {
  name?: string
  color?: string | null
  archived?: boolean
  family_member?: boolean
}

export interface Game {
  id: number
  name: string
  labels: string[]
  min_players: number | null
  max_players: number | null
  est_minutes: number | null
  /** The game's page on any website (BoardGameGeek, a shop such as Zacatrus, …). */
  link: string | null
  /** Where the game is played online, usually its Board Game Arena page. */
  online_game_url: string | null
  /** The picture to show: its copy on this server ("/images/…") when downloaded, else image_source. */
  image: string | null
  /** The picture's https URL, usually from BoardGameGeek: what the form edits (as GameInput.image). */
  image_source: string | null
  /** Only from create and update: the picture could not be downloaded, so it is shown from its website. */
  image_download_failed?: boolean
  notes: string | null
  /** The owning member's id, or null when the game is yours. */
  owned_by: number | null
  archived_at: string | null
  /** Number of play sessions; a game with sessions can be archived but not deleted (R3). */
  session_count: number
  /** Date of the latest session (YYYY-MM-DD), or null if never played. */
  last_played_on: string | null
  /** Average session duration in minutes (rounded), or null if never played. */
  avg_minutes: number | null
  /** Average stars (1–5), or null if not rated. */
  avg_rating: number | null
  rating_count: number
}

export interface GameInput {
  name?: string
  labels?: string[]
  min_players?: number | null
  max_players?: number | null
  est_minutes?: number | null
  link?: string | null
  online_game_url?: string | null
  image?: string | null
  notes?: string | null
  owned_by?: number | null
  archived?: boolean
}

export const GAME_SORTS = ['name', 'duration', 'avg_duration', 'players', 'plays', 'last_played', 'rating'] as const
export type GameSort = (typeof GAME_SORTS)[number]
export type SortOrder = 'asc' | 'desc'

export interface GameListQuery {
  q?: string
  /** Games must have all of these labels. */
  label?: string[]
  /** Default: active only. */
  archived?: boolean | 'all'
  sort?: GameSort
  order?: SortOrder
}

export interface Player {
  id: number
  name: string
  color: string | null
  archived: boolean
  /** One of the session's winners (R12). */
  won: boolean
}

export interface Session {
  id: number
  game_id: number
  game_name: string
  game_image: string | null
  /** Calendar date YYYY-MM-DD (no time zone). */
  played_on: string
  duration_minutes: number
  notes: string | null
  created_at: string
  players: Player[]
}

export interface SessionInput {
  game_id?: number
  played_on?: string
  duration_minutes?: number
  notes?: string | null
  member_ids?: number[]
  /** Must be a subset of member_ids; empty for no winner (R12). */
  winner_ids?: number[]
}

/** A scoreboard entry: plays count only sessions that have a winner (R12). */
export interface Score {
  id: number
  name: string
  color: string | null
  archived: boolean
  wins: number
  plays: number
  /** The game(s) this member has won most often; several on a tie, empty with no wins. */
  top_games: { game_id: number; name: string; image: string | null }[]
}

export interface SessionListQuery {
  game_id?: number
  member_id?: number
  from?: string
  to?: string
}

/** A member's entry in a game's ratings: everyone who played it or rated it. */
export interface Rater {
  member_id: number
  name: string
  color: string | null
  archived: boolean
  plays: number
  stars: number | null
  updated_at: string | null
  /** False until the member has played the game (R5). */
  can_rate: boolean
}

export interface GameRatings {
  game_id: number
  avg_rating: number | null
  rating_count: number
  members: Rater[]
}

export interface Stats {
  /** All sessions, including archived games'. */
  sessions: number
  total_minutes: number
  active_games: number
  /** Active games only, at most 5 each. */
  most_played: Game[]
  /** Never-played games first. */
  least_recently_played: Game[]
}

export interface AdminStatus {
  password_set: boolean
  /** Set by the server's ADMIN_PASSWORD: it cannot be changed in the app. */
  from_env: boolean
  logged_in: boolean
}

export interface AdminSettings {
  bgg_enabled: boolean
  bgg_api_key: string
  /** Overrides the server's FLARESOLVERR_URL when set. */
  flaresolverr_url: string
  /** "Fetch metadata if possible" per website; BGG has none, as it always wins. */
  zacatrus_fetch_metadata: boolean
  bga_fetch_metadata: boolean
  /** Download game pictures and serve them from this server; off shows them from their websites. */
  download_images: boolean
}
