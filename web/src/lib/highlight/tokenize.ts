export type TokenKind = 'keyword' | 'string' | 'comment' | 'number' | 'type'

export type Token = { text: string; kind?: TokenKind }

type Spec = {
  keywords: string
  line?: string[]
  block?: [string, string]
  quotes: string
  fold?: boolean
  pascal?: boolean
  vars?: boolean
  keys?: boolean
  tags?: boolean
}

const web = (extra: string): string =>
  `break case catch class const continue default delete do else enum export extends false finally for function if import in instanceof new null return static super switch this throw true try typeof undefined var void while with yield async await let of from as type interface implements readonly private public protected abstract declare namespace keyof satisfies ${extra}`

const specs = {
  go: {
    keywords:
      'break case chan const continue default defer else fallthrough for func go goto if import interface map package range return select struct switch type var true false nil iota string int int8 int16 int32 int64 uint uint8 uint16 uint32 uint64 uintptr float32 float64 bool byte rune error any make new len cap append copy delete panic recover',
    line: ['//'],
    block: ['/*', '*/'],
    quotes: '"`\'',
    pascal: true,
  },
  ts: {
    keywords: web('string number boolean unknown never any object symbol bigint'),
    line: ['//'],
    block: ['/*', '*/'],
    quotes: '"\'`',
    pascal: true,
  },
  js: { keywords: web(''), line: ['//'], block: ['/*', '*/'], quotes: '"\'`', pascal: true },
  python: {
    keywords:
      'and as assert async await break class continue def del elif else except False finally for from global if import in is lambda None nonlocal not or pass raise return True try while with yield self cls print len range',
    line: ['#'],
    quotes: '"\'',
    pascal: true,
  },
  rust: {
    keywords:
      'as async await break const continue crate dyn else enum extern false fn for if impl in let loop match mod move mut pub ref return self Self static struct super trait true type unsafe use where while u8 u16 u32 u64 u128 usize i8 i16 i32 i64 i128 isize f32 f64 bool char str String Vec Option Result Some None Ok Err Box',
    line: ['//'],
    block: ['/*', '*/'],
    quotes: '"\'',
    pascal: true,
  },
  csharp: {
    keywords:
      'abstract as async await base bool break byte case catch char checked class const continue decimal default delegate do double else enum event explicit extern false finally fixed float for foreach goto if implicit in int interface internal is lock long namespace new null object operator out override params private protected public readonly ref return sbyte sealed short sizeof stackalloc static string struct switch this throw true try typeof uint ulong unchecked unsafe ushort using var virtual void volatile while record init get set',
    line: ['//'],
    block: ['/*', '*/'],
    quotes: '"\'',
    pascal: true,
  },
  java: {
    keywords:
      'abstract assert boolean break byte case catch char class const continue default do double else enum extends final finally float for goto if implements import instanceof int interface long native new null package private protected public return short static strictfp super switch synchronized this throw throws transient true false try var void volatile while record sealed permits',
    line: ['//'],
    block: ['/*', '*/'],
    quotes: '"\'',
    pascal: true,
  },
  shell: {
    keywords:
      'if then else elif fi for while until do done case esac in function select time return exit break continue export local readonly declare unset set shift source alias trap echo cd test true false',
    line: ['#'],
    quotes: '"\'`',
    vars: true,
  },
  docker: {
    keywords:
      'FROM RUN CMD LABEL EXPOSE ENV ADD COPY ENTRYPOINT VOLUME USER WORKDIR ARG ONBUILD STOPSIGNAL HEALTHCHECK SHELL AS',
    line: ['#'],
    quotes: '"\'',
    vars: true,
  },
  yaml: { keywords: 'true false null yes no on off', line: ['#'], quotes: '"\'', keys: true },
  json: { keywords: 'true false null', quotes: '"', keys: true },
  css: {
    keywords: 'important inherit initial unset none auto',
    block: ['/*', '*/'],
    quotes: '"\'',
    vars: true,
    keys: true,
  },
  html: { keywords: '', block: ['<!--', '-->'], quotes: '"\'', tags: true },
  sql: {
    keywords:
      'select from where and or not in is null as join left right inner outer full cross on group by order having limit offset insert into values update set delete create alter drop table index view database primary key foreign references unique default constraint distinct union all case when then else end exists between like ilike asc desc with returning begin commit rollback count sum avg min max',
    line: ['--'],
    block: ['/*', '*/'],
    quotes: '"\'`',
    fold: true,
  },
  markdown: { keywords: '', quotes: '`' },
} satisfies Record<string, Spec>

export type Language = keyof typeof specs

const byExtension: Record<string, Language> = {
  go: 'go',
  ts: 'ts',
  tsx: 'ts',
  mts: 'ts',
  cts: 'ts',
  js: 'js',
  jsx: 'js',
  mjs: 'js',
  cjs: 'js',
  py: 'python',
  rs: 'rust',
  cs: 'csharp',
  java: 'java',
  sh: 'shell',
  bash: 'shell',
  zsh: 'shell',
  yml: 'yaml',
  yaml: 'yaml',
  json: 'json',
  jsonc: 'json',
  css: 'css',
  scss: 'css',
  html: 'html',
  htm: 'html',
  xml: 'html',
  svg: 'html',
  sql: 'sql',
  md: 'markdown',
  markdown: 'markdown',
}

/** The language of a file from its name, or null when it is not one of the supported ones. */
export const languageOf = (filename: string): Language | null => {
  const name = (filename.split('/').pop() ?? '').toLowerCase()
  if (name === 'dockerfile' || name.startsWith('dockerfile.') || name.endsWith('.dockerfile')) return 'docker'
  const dot = name.lastIndexOf('.')
  if (dot < 0) return null
  const ext = name.slice(dot + 1)
  return Object.hasOwn(byExtension, ext) ? (byExtension[ext] ?? null) : null
}

const escape = (s: string): string => s.replace(/[.*+?^${}()|[\]\\/-]/g, '\\$&')

const compiled = new Map<Language, { re: RegExp; spec: Spec; words: Set<string> }>()

const compile = (lang: Language) => {
  const hit = compiled.get(lang)
  if (hit) return hit
  const spec: Spec = specs[lang]
  const parts: string[] = []
  if (spec.block) parts.push(`(?<block>${escape(spec.block[0])}.*?(?:${escape(spec.block[1])}|$))`)
  if (spec.line) parts.push(`(?<line>(?:${spec.line.map(escape).join('|')}).*$)`)
  if (spec.tags) parts.push(String.raw`(?<tag></?[A-Za-z][\w:-]*)`)
  if (spec.keys)
    parts.push(String.raw`(?<key>(?:"[^"\\]*"|'[^'\\]*'|[A-Za-z_][\w.-]*|--[\w-]+)(?=\s*:(?!\/\/)))`)
  if (spec.quotes) {
    const q = spec.quotes.split('').map((c) => `${escape(c)}(?:\\\\.|[^${escape(c)}\\\\])*(?:${escape(c)}|$)`)
    parts.push(`(?<string>${q.join('|')})`)
  }
  if (spec.vars) parts.push(String.raw`(?<var>\$\{[^}]*\}|\$[A-Za-z_]\w*)`)
  if (lang === 'markdown')
    parts.push(String.raw`(?<head>^\s{0,3}#{1,6}\s.*$)`, String.raw`(?<mark>^\s*(?:[-*+]|\d+\.)\s)`)
  parts.push(
    String.raw`(?<number>\b(?:0[xX][\da-fA-F_]+|\d[\d_]*(?:\.\d+)?(?:[eE][+-]?\d+)?)(?:%|px|rem|em|ms|s|vh|vw)?\b|#[\da-fA-F]{3,8}\b)`,
  )
  parts.push(String.raw`(?<word>[A-Za-z_][\w]*)`)
  const out = {
    re: new RegExp(parts.join('|'), 'g'),
    spec,
    words: new Set(
      spec.keywords
        .split(' ')
        .filter(Boolean)
        .map((w) => (spec.fold ? w.toLowerCase() : w)),
    ),
  }
  compiled.set(lang, out)
  return out
}

const MAX_LINE = 2000

const push = (out: Token[], text: string, kind?: TokenKind): void => {
  if (text === '') return
  const last = out.at(-1)
  if (last && last.kind === kind) last.text += text
  else out.push(kind ? { text, kind } : { text })
}

/** Splits one line of source into tokens; the text is returned as data, never as markup, and the pieces always join back into the line. */
export const tokenize = (lang: Language, line: string): Token[] => {
  if (line.length > MAX_LINE) return [{ text: line }]
  const { re, spec, words } = compile(lang)
  if (spec.block?.[0] === '/*' && /^\s*\*(?!\/)|^\s*\*\/\s*$/.test(line) && line.trim() !== '')
    return [{ text: line, kind: 'comment' }]
  const out: Token[] = []
  re.lastIndex = 0
  let at = 0
  for (let m = re.exec(line); m !== null; m = re.exec(line)) {
    if (m[0] === '') {
      re.lastIndex++
      continue
    }
    push(out, line.slice(at, m.index))
    at = m.index + m[0].length
    const g = m.groups ?? {}
    const text = m[0]
    if (g.block !== undefined || g.line !== undefined) push(out, text, 'comment')
    else if (g.head !== undefined) push(out, text, 'keyword')
    else if (g.mark !== undefined) push(out, text, 'number')
    else if (g.tag !== undefined) push(out, text, 'keyword')
    else if (g.key !== undefined) push(out, text, 'type')
    else if (g.string !== undefined) push(out, text, 'string')
    else if (g.var !== undefined) push(out, text, 'type')
    else if (g.number !== undefined) push(out, text, 'number')
    else {
      const w = spec.fold ? text.toLowerCase() : text
      if (words.has(w)) push(out, text, 'keyword')
      else if (spec.pascal && /^[A-Z][A-Za-z0-9]*[a-z][A-Za-z0-9]*$/.test(text)) push(out, text, 'type')
      else push(out, text)
    }
  }
  push(out, line.slice(at))
  return out
}
