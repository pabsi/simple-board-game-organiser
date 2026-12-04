/** Default member colours, assigned in order to new members. */
export const PALETTE = ['#e11d48', '#2563eb', '#16a34a', '#d97706', '#7c3aed', '#0891b2', '#db2777', '#65a30d']

/** Returns the first palette colour not in used, cycling if all are taken. */
export function nextColor(used: (string | null)[]): string {
  const taken = new Set(used.map((c) => c?.toLowerCase()))
  return PALETTE.find((c) => !taken.has(c)) ?? PALETTE[used.length % PALETTE.length]!
}

/**
 * Black or white text, whichever contrasts more with a #rrggbb background.
 * Uses WCAG relative luminance; 0.179 is where both give equal contrast.
 */
export function textOn(hex: string): string {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b > 0.179 ? '#000' : '#fff'
}
