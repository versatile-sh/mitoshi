const { env } = require('node:process')
const { defineConfig } = require('cypress')
const guide = require('./cypress.guide.js')

module.exports = defineConfig({
  ...guide,
  video: false,
  e2e: {
    ...guide.e2e,
    baseUrl: 'http://127.0.0.1:4173',
    supportFile: env.PLAIN ? false : 'cypress/support/e2e.js',
  },
})
