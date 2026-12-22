const { env } = require('node:process')
const { defineConfig } = require('cypress')
const guide = require('./cypress.guide.js')

const isPlain = Boolean(env.PLAIN)

module.exports = defineConfig({
  ...guide,
  expose: isPlain ? {} : guide.expose,
  viewportWidth: 1280,
  viewportHeight: 720,
  e2e: {
    baseUrl: 'http://127.0.0.1:4173',
    setupNodeEvents(on) {
      guide.e2e.setupNodeEvents(on)
      on('after:spec', (spec, results) => {
        const took = (results?.tests ?? []).map((test) => test.duration).sort((a, b) => a - b)
        console.log(`${spec.name} ${isPlain ? 'without' : 'with'} the collector: median ${took[took.length >> 1]} ms of ${took.length} tests`)
      })
    },
  },
})
