export type Inline =
  | { t: 'text'; v: string }
  | { t: 'code'; v: string }
  | { t: 'strong'; c: Inline[] }
  | { t: 'em'; c: Inline[] }
  | { t: 'link'; href: string; c: Inline[] }

export type Block =
  | { t: 'heading'; level: number; id: string; c: Inline[] }
  | { t: 'para'; c: Inline[] }
  | { t: 'code'; lang: string; v: string }
  | { t: 'list'; ordered: boolean; items: Inline[][] }
  | { t: 'table'; head: Inline[][]; rows: Inline[][][] }
  | { t: 'quote'; c: Inline[] }
  | { t: 'rule' }

export type LinkTarget =
  | { kind: 'external'; href: string }
  | { kind: 'guide'; slug: string; anchor: string | null }
  | { kind: 'anchor'; id: string }
  | { kind: 'none' }

const ESCAPABLE = /[\\`*_{}[\]()#+\-.!|<>]/
const LINK = /^\[([^\]]*)\]\(([^)\s]*)\)/
const IMAGE = /^!\[([^\]]*)\]\(([^)\s]*)\)/

/** Decides what a Markdown link may do: only http(s), another guide, or an anchor; anything else stays text. */
export const linkTarget = (href: string): LinkTarget => {
  if (/^https?:\/\//i.test(href)) return { kind: 'external', href }
  const guide = /^(\d\d-[a-z0-9-]+)\.md(?:#([\w-]+))?$/.exec(href)
  if (guide?.[1]) return { kind: 'guide', slug: guide[1], anchor: guide[2] ?? null }
  const anchor = /^#([\w-]+)$/.exec(href)
  if (anchor?.[1]) return { kind: 'anchor', id: anchor[1] }
  return { kind: 'none' }
}

export const slugify = (text: string): string =>
  text
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s-]/gu, '')
    .trim()
    .replace(/\s+/g, '-')

const plain = (nodes: Inline[]): string =>
  nodes
    .map((n) =>
      n.t === 'text' || n.t === 'code'
        ? n.v
        : n.t === 'strong' || n.t === 'em' || n.t === 'link'
          ? plain(n.c)
          : '',
    )
    .join('')

export const parseInline = (src: string): Inline[] => {
  const out: Inline[] = []
  let buf = ''
  const flush = () => {
    if (buf) out.push({ t: 'text', v: buf })
    buf = ''
  }
  let i = 0
  while (i < src.length) {
    const ch = src.charAt(i)
    const next = src.charAt(i + 1)
    if (ch === '\\' && next && ESCAPABLE.test(next)) {
      buf += next
      i += 2
      continue
    }
    if (ch === '`') {
      const end = src.indexOf('`', i + 1)
      if (end > i) {
        flush()
        out.push({ t: 'code', v: src.slice(i + 1, end) })
        i = end + 1
        continue
      }
    }
    if (ch === '*' && next === '*') {
      const end = src.indexOf('**', i + 2)
      if (end > i + 2) {
        flush()
        out.push({ t: 'strong', c: parseInline(src.slice(i + 2, end)) })
        i = end + 2
        continue
      }
    }
    if (ch === '*' && next && next !== ' ' && next !== '*') {
      const end = src.indexOf('*', i + 1)
      if (end > i + 1 && src.charAt(end - 1) !== ' ') {
        flush()
        out.push({ t: 'em', c: parseInline(src.slice(i + 1, end)) })
        i = end + 1
        continue
      }
    }
    if (ch === '!') {
      const m = IMAGE.exec(src.slice(i))
      if (m) {
        buf += m[1] ?? ''
        i += m[0].length
        continue
      }
    }
    if (ch === '[') {
      const m = LINK.exec(src.slice(i))
      if (m) {
        flush()
        out.push({ t: 'link', href: m[2] ?? '', c: parseInline(m[1] ?? '') })
        i += m[0].length
        continue
      }
    }
    buf += ch
    i++
  }
  flush()
  return out
}

const splitCells = (line: string): string[] => {
  const cells: string[] = []
  let cur = ''
  let code = false
  const body = line.trim().replace(/^\|/, '')
  for (let i = 0; i < body.length; i++) {
    const ch = body.charAt(i)
    if (ch === '\\' && body.charAt(i + 1) === '|') {
      cur += '|'
      i++
    } else if (ch === '`') {
      code = !code
      cur += ch
    } else if (ch === '|' && !code) {
      cells.push(cur.trim())
      cur = ''
    } else cur += ch
  }
  if (cur.trim() !== '') cells.push(cur.trim())
  return cells
}

const isSeparator = (line: string): boolean => /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/.test(line)

const LIST = /^(\s*)([-*]|\d+\.)\s+(.*)$/

const startsBlock = (line: string, next: string): boolean =>
  line.startsWith('```') ||
  /^#{1,6}\s/.test(line) ||
  /^\s*>/.test(line) ||
  LIST.test(line) ||
  /^-{3,}\s*$/.test(line) ||
  (line.trim().startsWith('|') && isSeparator(next))

/** Parses the small Markdown subset of the guides (headings, paragraphs, lists, tables, code, quotes) into blocks. */
export const parseMarkdown = (src: string): Block[] => {
  const lines = src.replace(/\r\n?/g, '\n').split('\n')
  const blocks: Block[] = []
  const seen = new Map<string, number>()
  const uniqueId = (text: string): string => {
    const base = slugify(text)
    const n = seen.get(base) ?? 0
    seen.set(base, n + 1)
    return n === 0 ? base : `${base}-${n}`
  }
  let i = 0
  while (i < lines.length) {
    const line = lines[i] ?? ''
    const next = lines[i + 1] ?? ''
    if (line.trim() === '') {
      i++
      continue
    }
    const fence = /^```\s*([\w-]*)\s*$/.exec(line)
    if (fence) {
      const body: string[] = []
      i++
      while (i < lines.length && !/^```\s*$/.test(lines[i] ?? '')) {
        body.push(lines[i] ?? '')
        i++
      }
      i++
      blocks.push({ t: 'code', lang: fence[1] ?? '', v: body.join('\n') })
      continue
    }
    const heading = /^(#{1,6})\s+(.*?)\s*#*\s*$/.exec(line)
    if (heading) {
      const c = parseInline(heading[2] ?? '')
      blocks.push({ t: 'heading', level: (heading[1] ?? '#').length, id: uniqueId(plain(c)), c })
      i++
      continue
    }
    if (/^-{3,}\s*$/.test(line)) {
      blocks.push({ t: 'rule' })
      i++
      continue
    }
    if (line.trim().startsWith('|') && isSeparator(next)) {
      const head = splitCells(line).map(parseInline)
      const rows: Inline[][][] = []
      i += 2
      while (i < lines.length && (lines[i] ?? '').trim().startsWith('|')) {
        rows.push(splitCells(lines[i] ?? '').map(parseInline))
        i++
      }
      blocks.push({ t: 'table', head, rows })
      continue
    }
    if (/^\s*>/.test(line)) {
      const body: string[] = []
      while (i < lines.length && /^\s*>/.test(lines[i] ?? '')) {
        body.push((lines[i] ?? '').replace(/^\s*>\s?/, ''))
        i++
      }
      blocks.push({ t: 'quote', c: parseInline(body.join(' ').trim()) })
      continue
    }
    const item = LIST.exec(line)
    if (item) {
      const ordered = /\d/.test(item[2] ?? '')
      const items: string[] = []
      while (i < lines.length) {
        const cur = lines[i] ?? ''
        const m = LIST.exec(cur)
        if (m) {
          if (/\d/.test(m[2] ?? '') !== ordered && (m[1] ?? '') === '') break
          items.push(m[3] ?? '')
          i++
        } else if (cur.trim() !== '' && /^\s+/.test(cur) && items.length > 0) {
          items[items.length - 1] += ` ${cur.trim()}`
          i++
        } else break
      }
      blocks.push({ t: 'list', ordered, items: items.map(parseInline) })
      continue
    }
    const para: string[] = [line.trim()]
    i++
    while (
      i < lines.length &&
      (lines[i] ?? '').trim() !== '' &&
      !startsBlock(lines[i] ?? '', lines[i + 1] ?? '')
    ) {
      para.push((lines[i] ?? '').trim())
      i++
    }
    blocks.push({ t: 'para', c: parseInline(para.join(' ')) })
  }
  return blocks
}
