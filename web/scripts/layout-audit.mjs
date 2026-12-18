import { writeFileSync } from 'node:fs'
import { layoutChecks } from '../e2e/layoutChecks.ts'

const args = process.argv.slice(2)
const flag = (name) => args.includes(`--${name}`)
const value = (name) => {
  const at = args.indexOf(`--${name}`)
  return at === -1 ? undefined : args[at + 1]
}

if (flag('help')) {
  process.stdout.write(
    [
      'layout-audit: prints the in-page layout checks of web/e2e/layoutChecks.ts.',
      '  node scripts/layout-audit.mjs                 expression to paste in a browser console or a javascript_tool call',
      '  node scripts/layout-audit.mjs --bookmarklet   javascript: URL to save as a bookmark',
      '  node scripts/layout-audit.mjs --out FILE      write the output to FILE',
      'The expression returns { url, viewport, scanned, violations[] }.',
      '',
    ].join('\n'),
  )
  process.exit(0)
}

const expression = `(${layoutChecks.toString()})()`
const report = `(() => { const r = (${layoutChecks.toString()})(); console.table(r.violations); return r })()`
const output = flag('bookmarklet') ? `javascript:${encodeURIComponent(report)}` : expression

const out = value('out')
if (out) writeFileSync(out, `${output}\n`)
else process.stdout.write(`${output}\n`)
