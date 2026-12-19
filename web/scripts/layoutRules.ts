export type RuleId =
  | 'clip-fixed-size'
  | 'viewport-unit'
  | 'min-height-zero'
  | 'negative-margin'
  | 'contain-size'
  | 'row-squeeze'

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
    for (const d of block.decls) {
      const v = d.value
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
