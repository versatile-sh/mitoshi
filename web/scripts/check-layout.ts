import { readdirSync, readFileSync } from 'node:fs'
import { join, relative } from 'node:path'
import { allowlist } from './layoutAllowlist.ts'
import { judge, rules, scan, type Finding } from './layoutRules.ts'
import { rowAllowlist } from './rowAllowlist.ts'
import { judgeRows, rowRule, scanRows, type RowFinding } from './rowLinks.ts'

const root = join(import.meta.dirname, '..')
const source = join(root, 'src')

const sheets = (): string[] =>
  readdirSync(source, { recursive: true, encoding: 'utf8' })
    .filter((name) => name.endsWith('.css'))
    .map((name) => join('src', name))
    .sort()

const components = (): string[] =>
  readdirSync(source, { recursive: true, encoding: 'utf8' })
    .filter((name) => name.endsWith('.tsx') && !name.endsWith('.test.tsx'))
    .map((name) => join('src', name))
    .sort()

const texts = new Map(components().map((file) => [file, readFileSync(join(root, file), 'utf8')] as const))
const rowFindings: RowFinding[] = [...texts].flatMap(([file, text]) => scanRows(file, text))
const rowVerdict = judgeRows(rowFindings, texts, rowAllowlist)

const findings: Finding[] = sheets().flatMap((file) => scan(file, readFileSync(join(root, file), 'utf8')))
const verdict = judge(findings, allowlist)
const lines: string[] = []

for (const f of verdict.violations)
  lines.push(`${f.file}:${f.line}  ${f.rule}  ${f.selector} { ${f.declaration} }\n    ${rules[f.rule]}`)
for (const a of verdict.invalid)
  lines.push(`allowlist entry without a real reason: ${a.file} ${a.rule} ${a.selector}`)
for (const a of verdict.stale)
  lines.push(`stale allowlist entry, remove it: ${a.file} ${a.rule} ${a.selector}`)

for (const f of rowVerdict.violations)
  lines.push(`${f.file}:${f.line}  row-link  <${f.tag} key=...> with ${f.links} link(s)\n    ${rowRule}`)
for (const a of rowVerdict.invalid)
  lines.push(`row allowlist entry without a real reason: ${a.file} ${a.match}`)
for (const a of rowVerdict.stale) lines.push(`stale row allowlist entry, remove it: ${a.file} ${a.match}`)

const count = sheets().length
const failed =
  verdict.violations.length +
  verdict.invalid.length +
  verdict.stale.length +
  rowVerdict.violations.length +
  rowVerdict.invalid.length +
  rowVerdict.stale.length

if (failed > 0) {
  process.stderr.write(`${lines.join('\n')}\n\ncheck-layout: ${failed} problem(s) in ${count} stylesheets\n`)
  process.stderr.write(
    `Fix the rule so the box can grow with its content, or add an entry with a reason to ${relative(root, join(root, 'scripts/layoutAllowlist.ts'))}.\n` +
      `Give a row with a link the class row-link on that link, or add an entry with a reason to ${relative(root, join(root, 'scripts/rowAllowlist.ts'))}.\n`,
  )
  process.exit(1)
}

process.stdout.write(
  `check-layout: ${count} stylesheets, ${verdict.violations.length} violations, ${verdict.allowed.length} allowlisted with a reason, ${allowlist.length} allowlist entries; ${texts.size} components, ${rowVerdict.violations.length} rows without a stretched link, ${rowAllowlist.length} row allowlist entries\n`,
)
