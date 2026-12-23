import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** Fails unless a folder holds exactly the runs the config asks for: every page, as often as numberOfRuns. */
const [config, dir] = process.argv.slice(2)
const { url: urls, numberOfRuns } = JSON.parse(readFileSync(config, 'utf8')).ci.collect
const count = new Map(urls.map((url) => [url, 0]))
for (const name of readdirSync(dir).filter((n) => /^lhr-\d+\.json$/.test(n))) {
  const { requestedUrl } = JSON.parse(readFileSync(join(dir, name), 'utf8'))
  count.set(requestedUrl, (count.get(requestedUrl) ?? Number.NaN) + 1)
}
const wrong = [...count].filter(([, runs]) => runs !== numberOfRuns)
for (const [url, runs] of wrong) console.error(`::error::${url} has ${runs} runs in ${dir}, not ${numberOfRuns}`)
if (wrong.length > 0) process.exit(1)
console.log(`${dir}: ${count.size} pages, ${numberOfRuns} runs of each`)
