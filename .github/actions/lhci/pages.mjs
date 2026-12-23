import { readFileSync } from 'node:fs'

/** Prints the pages that one part of the work measures, a line for each preset: the preset, then its pages. */
const [config, part, parts] = process.argv.slice(2)
const { url: urls } = JSON.parse(readFileSync(config, 'utf8')).ci.collect
const all = ['mobile', 'desktop'].flatMap((preset) => urls.map((url) => ({ preset, url })))
const from = (n) => Math.floor((n * all.length) / Number(parts))
const mine = Map.groupBy(all.slice(from(Number(part)), from(Number(part) + 1)), ({ preset }) => preset)
for (const [preset, pages] of mine) console.log([preset, ...pages.map(({ url }) => url)].join(' '))
