const { mkdirSync, readFileSync, writeFileSync } = require('node:fs')
const { dirname, join } = require('node:path')

const guide = readFileSync(join(__dirname, '../../docs/guide/28-interface-and-accessibility.md'), 'utf8')

const files = {
  'mitoshi-interface.js': '// mitoshi-interface.js',
  'cypress/support/mitoshi-interface.js': '// mitoshi-interface.js',
  'interface-fixture.js': '// interface-fixture.js',
  'cypress/support/e2e.js': '// cypress/support/e2e.js',
  'cypress.guide.js': '// cypress.config.js',
}

for (const [name, first] of Object.entries(files)) {
  const start = guide.indexOf(`\`\`\`js\n${first}\n`)
  if (start < 0) throw new Error(`the guide has no file that starts with ${first}`)
  const path = join(__dirname, name)
  mkdirSync(dirname(path), { recursive: true })
  writeFileSync(path, guide.slice(start + 6, guide.indexOf('```', start + 6)))
}
