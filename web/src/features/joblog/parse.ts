import type { LineLevel, LogLine, LogSection, ParsedLog } from './types'

const timestamp = /^\d{4}-\d\d-\d\dT[\d:.]+Z ?/
const marker = /^##\[(error|warning|notice|command|debug)\]/
const group = '##[group]'
const endgroup = '##[endgroup]'
const failing = /^(--- FAIL:|FAIL\s|panic:|npm ERR!)|\berror TS\d+|\bError:/

const levelOf = (m: string | undefined): LineLevel => {
  switch (m) {
    case 'error':
    case 'warning':
    case 'notice':
    case 'command':
    case 'debug':
      return m
    default:
      return 'plain'
  }
}

export const parseLog = (text: string): ParsedLog => {
  const raw = text.split('\n')
  if (raw.at(-1) === '') raw.pop()
  const lines: LogLine[] = []
  const sections: LogSection[] = []
  const begin = (title: string): LogSection => {
    const prev = sections.at(-1)
    if (prev) prev.to = lines.length
    const s: LogSection = { index: sections.length, title, from: lines.length, to: lines.length }
    sections.push(s)
    return s
  }
  for (const [i, r] of raw.entries()) {
    const body = r.replace(/\r$/, '').replace(timestamp, '')
    if (body.startsWith(group)) {
      begin(body.slice(group.length).trim())
      continue
    }
    if (body.startsWith(endgroup)) continue
    const section = sections.at(-1) ?? begin('')
    const m = marker.exec(body)
    const level = levelOf(m?.[1])
    const shown = (m ? body.slice(m[0].length) : body).replaceAll('\t', '    ')
    lines.push({
      n: i + 1,
      text: shown,
      level,
      failing: level === 'error' || failing.test(shown),
      section: section.index,
    })
  }
  const last = sections.at(-1)
  if (last) last.to = lines.length
  return { lines, sections }
}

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
