import { stepLabel } from '../../model/read'
import type { StepView } from '../../model/types'
import { cutSteps, type Cut } from './stepLines'
import type { LineLevel, LogLine, LogSection, ParsedLog } from './types'

const timestamp = /^\d{4}-\d\d-\d\dT[\d:.]+Z ?/
const marker = /^(?:##\[(error|warning|notice|command|debug)\]|\[(command)\])/
const failing = /^(--- FAIL:|FAIL\s|panic:|npm ERR!)|\berror TS\d+|\bError:/
const GROUP = '##[group]'
const RUN = 'Run '
const NESTED = /^##\[(?:start|end)-action[ \]]/

const LEVELS: ReadonlyMap<string, LineLevel> = new Map([
  ['error', 'error'],
  ['warning', 'warning'],
  ['notice', 'notice'],
  ['command', 'command'],
  ['debug', 'debug'],
])

const passed = (step: StepView | undefined): boolean =>
  step?.conclusion === 'success' || step?.conclusion === 'skipped'

const sameName = (title: string, cut: Cut): boolean =>
  title === cut.step?.name || stepLabel(title).text === cut.title

type Block = 'script' | 'detail' | null

/** The lines of a log without the runner's own markers, one section per step that wrote; an error counts as a failure only in a step that did not pass. */
export const parseLog = (text: string, steps: readonly StepView[] = [], skipped = 0): ParsedLog => {
  const raw = text.replace(/^\uFEFF/, '').split('\n')
  if (raw.at(-1) === '') raw.pop()
  const rows = raw.map((r) => r.replace(/\r$/, '').replace(timestamp, ''))
  const times = raw.map((r) => r.slice(0, 19))
  const lines: LogLine[] = []
  const sections: LogSection[] = []
  for (const cut of cutSteps(rows, times, steps, skipped > 0)) {
    const section = sections.length
    const from = lines.length
    const quiet = passed(cut.step)
    let block: Block = null
    for (let i = cut.from; i < cut.to; i++) {
      const row = rows[i] ?? ''
      const n = skipped + i + 1
      if (row.startsWith(GROUP)) {
        const title = row.slice(GROUP.length).trim()
        const script = title.startsWith(RUN) && rows[i + 1]?.trim() === title.slice(RUN.length)
        block = script ? 'script' : title.startsWith(RUN) ? 'detail' : null
        if (!script && title !== '' && !sameName(title, cut))
          lines.push({ n, text: title, level: 'group', failing: false, section })
        continue
      }
      if (row.startsWith('##[endgroup]')) {
        block = null
        continue
      }
      if (NESTED.test(row)) continue
      if (block === 'script' && row.startsWith('shell: ')) block = 'detail'
      const m = marker.exec(row)
      const said = LEVELS.get(m?.[1] ?? m?.[2] ?? '')
      const level: LineLevel = said ?? (block === 'script' ? 'command' : (block ?? 'plain'))
      const shown = (m ? row.slice(m[0].length) : row).replaceAll('\t', '    ')
      const bad = level === 'error' || (level === 'plain' && failing.test(shown))
      lines.push({ n, text: shown, level, failing: bad && !quiet, section })
    }
    sections.push({ index: section, title: cut.title, from, to: lines.length, step: cut.step })
  }
  return { lines, sections }
}

/** The log of one step alone: its lines with their numbers in the whole log. */
export const onlyStep = (parsed: ParsedLog, step: number): ParsedLog => {
  const s = parsed.sections.find((x) => x.step?.number === step)
  if (!s) return { lines: [], sections: [] }
  const lines = parsed.lines
    .slice(s.from, s.to)
    .map(({ n, text, level, failing: bad }) => ({ n, text, level, failing: bad, section: 0 }))
  return { lines, sections: [{ ...s, index: 0, from: 0, to: lines.length }] }
}

/** How many errors each step reports; what a step that passed says about errors is its normal output. */
export const errorsIn = (sections: readonly LogSection[], lines: readonly LogLine[]): number[] =>
  sections.map((s) =>
    passed(s.step) ? 0 : lines.slice(s.from, s.to).filter((l) => l.level === 'error').length,
  )

export const indexOfLine = (lines: readonly LogLine[], n: number): number => {
  let lo = 0
  let hi = lines.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    const v = lines[mid]?.n ?? 0
    if (v === n) return mid
    if (v < n) lo = mid + 1
    else hi = mid - 1
  }
  return Math.max(0, Math.min(lines.length - 1, lo))
}

/** Where the failures of a log are: the lines the diagnosis names when the log has them, else the first line of each unbroken block that reads as one. */
export const failuresOf = (lines: readonly LogLine[], named: readonly number[] = []): number[] => {
  const [first, last] = [lines[0]?.n ?? 0, lines.at(-1)?.n ?? 0]
  const known = named.filter((n) => n >= first && n <= last).map((n) => indexOfLine(lines, n))
  if (known.length > 0) return [...new Set(known)].toSorted((a, b) => a - b)
  return lines.flatMap((l, i) => (l.failing && !lines[i - 1]?.failing ? [i] : []))
}
