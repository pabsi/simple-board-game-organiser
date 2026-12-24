/** Calendar export (RFC 5545) of a scheduled session, as an all-day event. */
import { useI18n } from 'vue-i18n'
import { parseDate } from './dates'
import { useGameFormat } from './format'

export interface IcsSession {
  id?: number
  game_name: string
  played_on: string
  duration_minutes: number
  notes: string | null
  players: { name: string }[]
}

const escape = (s: string) => s.replace(/[\\;,]/g, '\\$&').replace(/\r?\n/g, '\\n')

/** Folds a content line at 75 octets, never splitting a character (RFC 5545 §3.1). */
export function fold(line: string): string {
  const enc = new TextEncoder()
  let out = ''
  let len = 0
  for (const ch of line) {
    const n = enc.encode(ch).length
    if (len + n > 75) {
      out += '\r\n '
      len = 1
    }
    out += ch
    len += n
  }
  return out
}

/** YYYYMMDD of the date `days` after YYYY-MM-DD. */
function icsDate(iso: string, days = 0): string {
  const d = parseDate(iso)
  d.setDate(d.getDate() + days)
  return `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}${String(d.getDate()).padStart(2, '0')}`
}

export function buildIcs(s: IcsSession, description: string, now = new Date()): string {
  const stamp = now.toISOString().replace(/[-:]|\.\d+/g, '')
  return [
    'BEGIN:VCALENDAR',
    'VERSION:2.0',
    'PRODID:-//Board Game Organiser//EN',
    'BEGIN:VEVENT',
    `UID:session-${s.id ?? now.getTime()}@${location.host || 'board-game-organiser'}`,
    `DTSTAMP:${stamp}`,
    `DTSTART;VALUE=DATE:${icsDate(s.played_on)}`,
    `DTEND;VALUE=DATE:${icsDate(s.played_on, 1)}`,
    `SUMMARY:${escape(s.game_name)}`,
    `DESCRIPTION:${escape(description)}`,
    'END:VEVENT',
    'END:VCALENDAR',
  ]
    .map(fold)
    .join('\r\n') + '\r\n'
}

/** Downloads the session as an .ics file to import into a calendar. */
export function useSessionIcs() {
  const { t } = useI18n()
  const fmt = useGameFormat()
  return function download(s: IcsSession) {
    const description = [
      `${t('sessions.fields.players')}: ${s.players.map((p) => p.name).join(', ')}`,
      `${t('sessions.fields.duration')}: ${fmt.duration(s.duration_minutes)}`,
      s.notes ?? '',
    ].filter(Boolean).join('\n')
    const a = document.createElement('a')
    a.href = `data:text/calendar;charset=utf-8,${encodeURIComponent(buildIcs(s, description))}`
    a.download = `${s.game_name.replace(/[\\/:*?"<>|]/g, '')}-${s.played_on}.ics`
    a.click()
  }
}
