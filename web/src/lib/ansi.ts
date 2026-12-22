export type AnsiTone = 'danger' | 'ok' | 'warn' | 'info' | 'accent' | 'muted'
export type AnsiRun = { text: string; tone: AnsiTone | null; bold: boolean; dim: boolean }

const ESC = '\u001b'
const SEQUENCE = new RegExp(
  `${ESC}(?:\\[([0-9;:?]*)([ -/]*[@-~])|\\][^\\u0007${ESC}]*(?:\\u0007|${ESC}\\\\)|[@-Z\\\\-_])`,
  'g',
)
const TONES: readonly (AnsiTone | null)[] = [null, 'danger', 'ok', 'warn', 'info', 'accent', 'info', null]

const isControl = (c: string): boolean => {
  const n = c.charCodeAt(0)
  return (n < 32 && c !== '\n' && c !== '\t') || n === 127
}

const clean = (s: string): string =>
  Array.from(s)
    .filter((c) => !isControl(c))
    .join('')

const apply = (codes: string, style: Omit<AnsiRun, 'text'>): Omit<AnsiRun, 'text'> => {
  let next = style
  const parts = codes === '' ? [0] : codes.split(/[;:]/).map(Number)
  for (let i = 0; i < parts.length; i += 1) {
    const n = parts[i] ?? 0
    if (n === 0) next = { tone: null, bold: false, dim: false }
    else if (n === 1) next = { ...next, bold: true }
    else if (n === 2) next = { ...next, dim: true }
    else if (n === 22) next = { ...next, bold: false, dim: false }
    else if (n === 39) next = { ...next, tone: null }
    else if (n === 38 || n === 48) i += parts[i + 1] === 5 ? 2 : 4
    else if (n === 90) next = { ...next, tone: 'muted' }
    else if (n >= 30 && n <= 37) next = { ...next, tone: TONES[n - 30] ?? null }
    else if (n >= 91 && n <= 97) next = { ...next, tone: TONES[n - 90] ?? null }
  }
  return next
}

/** Splits terminal text into styled runs of plain text; every other control sequence is dropped, so the result is safe as text nodes. */
export const parseAnsi = (input: string): AnsiRun[] => {
  const runs: AnsiRun[] = []
  let style: Omit<AnsiRun, 'text'> = { tone: null, bold: false, dim: false }
  let at = 0
  const push = (raw: string): void => {
    const text = clean(raw)
    if (text) runs.push({ text, ...style })
  }
  for (const m of input.matchAll(SEQUENCE)) {
    push(input.slice(at, m.index))
    at = m.index + m[0].length
    if (m[2] === 'm') style = apply(m[1] ?? '', style)
  }
  push(input.slice(at))
  return runs
}
