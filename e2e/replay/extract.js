const { copyFileSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs')
const { dirname, join } = require('node:path')

const docs = join(__dirname, '../../docs')
const recorder = join(__dirname, '../../web/public/replay/mitoshi-replay.js')

const taken = {
  'cypress.guide.js': ['guide/27-end-to-end-tests.md', '// cypress.config.js'],
  'cypress/support/e2e.js': ['guide/27-end-to-end-tests.md', '// cypress/support/e2e.js'],
  'replay.mjs': ['REPLAY.md', '// replay.mjs'],
}

for (const [name, [page, first]] of Object.entries(taken)) {
  const text = readFileSync(join(docs, page), 'utf8')
  const start = text.indexOf(`\`\`\`js\n${first}\n`)
  if (start < 0) throw new Error(`${page} has no file that starts with ${first}`)
  const path = join(__dirname, name)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, text.slice(start + 6, text.indexOf('```', start + 6)))
}
for (const name of ['mitoshi-replay.js', 'cypress/support/mitoshi-replay.js']) copyFileSync(recorder, join(__dirname, name))
