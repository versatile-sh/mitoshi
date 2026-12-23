export type RuleId =
  | 'clip-fixed-size'
  | 'viewport-unit'
  | 'min-height-zero'
  | 'negative-margin'
  | 'contain-size'
  | 'row-squeeze'
  | 'unbounded-panel'
  | 'ragged-grid'
  | 'has-over-all'

export type Finding = {
  file: string
  line: number
  rule: RuleId
  selector: string
  declaration: string
}

export type Allow = {
  file: string
  rule: RuleId
  selector: string
  reason: string
}

type Decl = { prop: string; value: string; line: number }
type Block = { prelude: string; decls: Decl[]; chain: string[] }

export const rules: Record<RuleId, string> = {
  'clip-fixed-size':
    'overflow hidden or clip next to a fixed height or block-size: content past the box is cut',
  'viewport-unit': '100vh, 100dvh, 100svh or 100lvh: a box sized to the screen cannot grow with its content',
  'min-height-zero': 'min-height or min-block-size of 0: the box may shrink below its content',
  'negative-margin': 'a negative margin: the box can cover its neighbour',
  'contain-size': 'contain size or strict, or content-visibility: the box ignores its content when sized',
  'row-squeeze': 'a grid row with a 0 minimum: a row that can shrink below its content',
  'unbounded-panel':
    'a panel (.cell, .cell-body) with no max-block-size, a body that cannot scroll, or a size over 32rem: the panel can grow without limit',
  'ragged-grid':
    'repeat(auto-fill|auto-fit, minmax(12rem or more, ...)): the last row keeps empty tracks beside a short row; give the container the fill-grid class instead',
  'has-over-all':
    ':has() on a box and a rule for everything below it: each change inside the box styles all of it again; mark the box with an attribute instead',
}

const CARD_TRACK_REM = 12

const PANEL_MAX_REM = 32

const PANEL_SUBJECT = /\.cell(?![\w-])|\.cell-(?:body|scroll)(?![\w-])|\.cell-body-[\w-]+/

const PANEL_BODY_SUBJECT = /\.cell-body(?![\w-])|\.cell-body-[\w-]+/

const UNBOUND = new Set(['none', 'unset', 'initial', 'revert', 'revert-layer'])

const SIZE_PROPS = new Set([
  'max-block-size',
  'max-height',
  'block-size',
  'height',
  'min-block-size',
  'min-height',
])

const remOf = (value: string): number | undefined => {
  const m = /^(\d*\.?\d+)(rem|em|px)$/.exec(value.trim().toLowerCase())
  if (!m) return undefined
  const n = Number(m[1])
  return m[2] === 'px' ? n / 16 : n
}

const lastCompound = (selector: string): string => {
  let depth = 0
  let cut = -1
  for (let i = 0; i < selector.length; i += 1) {
    const ch = selector.charAt(i)
    if (ch === '(' || ch === '[') depth += 1
    else if (ch === ')' || ch === ']') depth = Math.max(0, depth - 1)
    else if (depth === 0 && (ch === ' ' || ch === '>' || ch === '+' || ch === '~')) cut = i
  }
  return selector.slice(cut + 1)
}

const LOOKS = /:(?:has|not|nth-[\w-]+)\(/

/** A compound without what it only looks at: `:not(.a):has(.b)` names nothing. */
const namesIn = (compound: string): string => {
  let rest = compound
  for (let m = LOOKS.exec(rest); m; m = LOOKS.exec(rest)) {
    let depth = 1
    let end = m.index + m[0].length
    for (; end < rest.length && depth > 0; end += 1) {
      const ch = rest.charAt(end)
      if (ch === '(') depth += 1
      else if (ch === ')') depth -= 1
    }
    rest = rest.slice(0, m.index) + rest.slice(end)
  }
  return rest.replace(/:(?:is|where)\(/g, ' ').replace(/::?[\w-]+/g, '')
}

const hasOverAll = (selector: string): boolean => {
  const last = lastCompound(selector)
  return selector.slice(0, -last.length).includes(':has(') && !/[.#[\w]/.test(namesIn(last))
}

const splitList = (prelude: string): string[] => {
  const parts: string[] = []
  let depth = 0
  let start = 0
  for (let i = 0; i < prelude.length; i += 1) {
    const ch = prelude.charAt(i)
    if (ch === '(' || ch === '[') depth += 1
    else if (ch === ')' || ch === ']') depth = Math.max(0, depth - 1)
    else if (depth === 0 && ch === ',') {
      parts.push(prelude.slice(start, i))
      start = i + 1
    }
  }
  parts.push(prelude.slice(start))
  return parts.map((p) => p.trim()).filter((p) => p !== '')
}

const subjectsOf = (prelude: string): string[] =>
  splitList(prelude)
    .filter((selector) => !selector.includes('.cell[data-large]'))
    .map(lastCompound)

const panelFinding = (prelude: string, d: Decl): boolean => {
  const subjects = subjectsOf(prelude).filter((s) => PANEL_SUBJECT.test(s))
  if (subjects.length === 0) return false
  const v = d.value.toLowerCase()
  if ((d.prop === 'max-block-size' || d.prop === 'max-height') && UNBOUND.has(v)) return true
  if (SIZE_PROPS.has(d.prop)) {
    const rem = remOf(v)
    if (rem !== undefined && rem > PANEL_MAX_REM) return true
  }
  if (d.prop === 'overflow' || d.prop === 'overflow-y' || d.prop === 'overflow-block') {
    const axis = d.prop === 'overflow' ? (v.split(' ').pop() ?? v) : v
    return axis === 'visible' && subjects.some((s) => PANEL_BODY_SUBJECT.test(s))
  }
  return false
}

const minmaxFloor = (value: string, from: number): number => {
  let depth = 1
  let end = from
  while (end < value.length && depth > 0) {
    const ch = value.charAt(end)
    if (ch === '(') depth += 1
    else if (ch === ')') depth -= 1
    end += 1
  }
  const first = value.slice(from, end - 1).split(/,(?![^(]*\))/)[0] ?? ''
  return Math.max(0, ...[...first.matchAll(/(\d*\.?\d+)(rem|em|px)/g)].map((m) => remOf(m[0]) ?? 0))
}

const raggedGrid = (value: string): boolean => {
  for (const m of value.matchAll(/repeat\(\s*auto-(?:fill|fit)\s*,\s*minmax\(/g)) {
    if (minmaxFloor(value, m.index + m[0].length) >= CARD_TRACK_REM) return true
  }
  return false
}

const KEEP_SIZE = new Set([
  'auto',
  'fit-content',
  'min-content',
  'max-content',
  'inherit',
  'initial',
  'unset',
  'revert',
])

const blank = (text: string): string => text.replace(/\/\*[\s\S]*?\*\//g, (m) => m.replace(/[^\n]/g, ' '))

const normal = (text: string): string => text.replace(/\s+/g, ' ').trim()

const blocksOf = (source: string): Block[] => {
  const text = blank(source)
  const blocks: Block[] = []
  const stack: Block[] = []
  let line = 1
  let buffer = ''
  let bufferLine = 1
  let depth = 0
  let quote = ''
  const flush = (): void => {
    const top = stack[stack.length - 1]
    const raw = buffer
    buffer = ''
    if (!top || raw.trim() === '') return
    const at = raw.indexOf(':')
    if (at === -1) return
    const prop = raw.slice(0, at).trim().toLowerCase()
    if (prop === '') return
    top.decls.push({ prop, value: normal(raw.slice(at + 1)), line: bufferLine })
  }
  for (const ch of text) {
    if (quote) {
      buffer += ch
      if (ch === quote) quote = ''
      if (ch === '\n') line += 1
      continue
    }
    if (ch === '"' || ch === "'") {
      if (buffer.trim() === '') bufferLine = line
      quote = ch
      buffer += ch
      continue
    }
    if (ch === '(') depth += 1
    if (ch === ')') depth = Math.max(0, depth - 1)
    if (depth === 0 && ch === '{') {
      const chain = stack.map((b) => b.prelude)
      const block: Block = { prelude: normal(buffer), decls: [], chain }
      stack.push(block)
      blocks.push(block)
      buffer = ''
      continue
    }
    if (depth === 0 && ch === ';') {
      flush()
      continue
    }
    if (depth === 0 && ch === '}') {
      flush()
      stack.pop()
      continue
    }
    if (buffer.trim() === '' && ch.trim() !== '') bufferLine = line
    buffer += ch
    if (ch === '\n') line += 1
  }
  return blocks
}

const isFixedSize = (value: string): boolean => !KEEP_SIZE.has(value.toLowerCase())

const clipsBlock = (decls: Decl[]): Decl | undefined =>
  decls.find((d) => {
    const v = d.value.toLowerCase()
    if (!/\b(hidden|clip)\b/.test(v)) return false
    if (d.prop === 'overflow' || d.prop === 'overflow-y' || d.prop === 'overflow-block') return true
    return (d.prop === 'overflow-x' || d.prop === 'overflow-inline') && /\bhidden\b/.test(v)
  })

const report = (block: Block, d: Decl, file: string, rule: RuleId, out: Finding[]): void => {
  out.push({
    file,
    line: d.line,
    rule,
    selector: block.prelude,
    declaration: `${d.prop}: ${d.value}`,
  })
}

/** Scans one stylesheet and returns every declaration that can make a box swallow or cover its content. */
export const scan = (file: string, source: string): Finding[] => {
  const out: Finding[] = []
  for (const block of blocksOf(source)) {
    if (block.prelude.startsWith('@') || block.decls.length === 0) continue
    const clip = clipsBlock(block.decls)
    const fixed = block.decls.find(
      (d) => (d.prop === 'height' || d.prop === 'block-size') && isFixedSize(d.value),
    )
    if (clip && fixed) report(block, fixed, file, 'clip-fixed-size', out)
    const [first] = block.decls
    if (first && splitList(block.prelude).some(hasOverAll)) report(block, first, file, 'has-over-all', out)
    for (const d of block.decls) {
      const v = d.value
      if (panelFinding(block.prelude, d)) report(block, d, file, 'unbounded-panel', out)
      if (d.prop === 'grid-template-columns' && raggedGrid(v)) report(block, d, file, 'ragged-grid', out)
      if (/(?<![\d.])100(?:dvh|svh|lvh|vh)\b/.test(v)) report(block, d, file, 'viewport-unit', out)
      if ((d.prop === 'min-height' || d.prop === 'min-block-size') && /^0(?:px|rem|em)?$/.test(v))
        report(block, d, file, 'min-height-zero', out)
      if (d.prop.startsWith('margin') && /(?:^|[\s(,])-(?:\d|\.\d|var\()|\*\s*-\d/.test(v))
        report(block, d, file, 'negative-margin', out)
      if (d.prop === 'contain' && /\b(size|strict)\b/.test(v)) report(block, d, file, 'contain-size', out)
      if (d.prop === 'content-visibility') report(block, d, file, 'contain-size', out)
      if (
        (d.prop === 'grid-template-rows' || d.prop === 'grid-auto-rows') &&
        /minmax\(\s*0(?:px|rem)?\s*,|(?:^|\s)0fr\b/.test(v)
      )
        report(block, d, file, 'row-squeeze', out)
    }
  }
  return out
}

const same = (a: string, b: string): boolean => normal(a) === normal(b)

export type Verdict = {
  violations: Finding[]
  allowed: Finding[]
  stale: Allow[]
  invalid: Allow[]
}

/** Splits findings into violations and allowlisted ones, and reports allowlist entries that are empty of reason or no longer match anything. */
export const judge = (findings: Finding[], allow: Allow[]): Verdict => {
  const used = new Set<Allow>()
  const violations: Finding[] = []
  const allowed: Finding[] = []
  for (const f of findings) {
    const hit = allow.find((a) => a.file === f.file && a.rule === f.rule && same(a.selector, f.selector))
    if (hit) {
      used.add(hit)
      allowed.push(f)
    } else violations.push(f)
  }
  const invalid = allow.filter((a) => a.reason.trim().length < 12)
  const stale = allow.filter((a) => !used.has(a))
  return { violations, allowed, stale, invalid }
}
