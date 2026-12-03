/** Default member colours, assigned in order to new members. */
export const PALETTE = ['#e11d48', '#2563eb', '#16a34a', '#d97706', '#7c3aed', '#0891b2', '#db2777', '#65a30d']

/** Returns the first palette colour not in used, cycling if all are taken. */
export function nextColor(used: (string | null)[]): string {
  const taken = new Set(used.map((c) => c?.toLowerCase()))
  return PALETTE.find((c) => !taken.has(c)) ?? PALETTE[used.length % PALETTE.length]!
}
