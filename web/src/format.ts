import { useI18n } from 'vue-i18n'

/** Formatting helpers for game attributes, in the active locale. */
export function useGameFormat() {
  const { t } = useI18n()

  function players(min: number | null, max: number | null): string {
    if (min !== null && max !== null) return min === max ? String(min) : t('format.playersRange', { min, max })
    if (min !== null) return t('format.playersMin', { min })
    if (max !== null) return t('format.playersMax', { max })
    return '—'
  }

  function duration(minutes: number | null): string {
    if (minutes === null) return '—'
    if (minutes < 60) return t('format.minutes', { n: minutes })
    const h = Math.floor(minutes / 60)
    const m = minutes % 60
    return m === 0 ? t('format.hours', { h }) : t('format.hoursMinutes', { h, m })
  }

  return { players, duration }
}
