import { request } from './client'
import type { Member, MemberInput, MemberPatch } from './types'

export { ApiError } from './client'
export type * from './types'

export const api = {
  setupStatus: () => request<{ completed: boolean }>('GET', '/api/setup/status'),
  completeSetup: (members: MemberInput[]) =>
    request<{ completed: boolean; members: Member[] }>('POST', '/api/setup', { members }),

  listMembers: (archived?: boolean) =>
    request<Member[]>('GET', archived === undefined ? '/api/members' : `/api/members?archived=${archived}`),
  createMember: (input: MemberInput) => request<Member>('POST', '/api/members', input),
  updateMember: (id: number, patch: MemberPatch) => request<Member>('PATCH', `/api/members/${id}`, patch),
}
