import type { Score } from './api'

/** Ties (same wins and win rate) share a rank: 1, 2, 2, 4. The API sorts best first. */
export function rankScores(scores: Score[]): (Score & { rank: number })[] {
  return scores.map((s, i, all) => {
    let rank = i + 1
    while (rank > 1 && all[rank - 2]!.wins === s.wins && all[rank - 2]!.wins * s.plays === s.wins * all[rank - 2]!.plays) rank--
    return { ...s, rank }
  })
}
