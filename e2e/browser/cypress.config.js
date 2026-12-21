// cypress.config.js
const { defineConfig } = require('cypress')
const { createHash } = require('node:crypto')
const { mkdirSync, writeFileSync } = require('node:fs')
const { join } = require('node:path')
const { env, pid } = require('node:process')

let launched = {}

function writeResults(spec, results) {
  if (!results || !results.stats) return
  const id = createHash('sha256').update(spec.relative).digest('hex').slice(0, 16)
  const name = [env.GITHUB_RUN_ATTEMPT || 1, env.SHARD || 0, pid, id].join('-') + '.json'
  mkdirSync('cypress/results', { recursive: true })
  writeFileSync(join('cypress/results', name), JSON.stringify({
    schema: 'mitoshi.cypress/1',
    cypress: launched.cypressVersion,
    browser: launched.browser && launched.browser.name,
    spec: spec.relative,
    started_at: results.stats.startedAt,
    ended_at: results.stats.endedAt,
    tests: (results.tests || []).map((t) => ({
      title: t.title,
      state: t.state,
      duration_ms: t.duration,
      error: t.displayError || '',
      attempts: (t.attempts || []).map((a) => ({ state: a.state })),
    })),
    screenshots: (results.screenshots || []).map((s) => ({ path: s.path })),
    video: results.video || '',
    error: results.error || '',
  }))
}

module.exports = defineConfig({
  retries: { runMode: 2, openMode: 0 },
  video: true,
  e2e: {
    setupNodeEvents(on) {
      on('before:run', (details) => { launched = details || {} })
      on('after:spec', writeResults)
    },
  },
})
