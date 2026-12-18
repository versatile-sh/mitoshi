export const rateTone = (v: number | null): string =>
  v === null ? 'muted' : v >= 90 ? 'is-ok' : v >= 70 ? 'is-warn' : 'is-bad'
