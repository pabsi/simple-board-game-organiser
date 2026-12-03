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
