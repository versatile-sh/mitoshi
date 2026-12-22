import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

/** The benchmarkIndex of the runners on which the default multiplier of Lighthouse stands for a phone. */
const REFERENCE_INDEX = 3260
const DEFAULT_MULTIPLIER = 4

const dir = process.argv[2]
const trial = readdirSync(dir).find((name) => /^lhr-.*\.json$/.test(name))
const { benchmarkIndex } = JSON.parse(readFileSync(join(dir, trial), 'utf8')).environment
const multiplier = Math.max(1, (DEFAULT_MULTIPLIER * benchmarkIndex) / REFERENCE_INDEX).toFixed(2)
console.error(`benchmarkIndex ${benchmarkIndex}: CPU multiplier ${multiplier}`)
console.log(multiplier)
