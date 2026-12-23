import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vite-plus/test'
import { SAMPLE_AT } from './transport'

const folder = join(import.meta.dirname, '../../public/demo')
const files = readdirSync(folder, { recursive: true, encoding: 'utf8' }).filter((f) => f.endsWith('.json'))
const looksAhead = new Set(['expires_at', 'next_check_at', 'reset', 'until'])
const dated = /"(\w+)":\s*"(20\d\d-\d\d-\d\dT\d\d:\d\d:\d\d)/g

const newerThanTheSample = (file: string): string[] =>
  [...readFileSync(join(folder, file), 'utf8').matchAll(dated)].flatMap(([, field = '', at = '']) =>
    at > SAMPLE_AT.slice(0, 19) && !looksAhead.has(field) ? [`${file}: ${field} ${at}`] : [],
  )

describe('the time of the sample data', () => {
  it('is the moment its generator writes as the end of every range', () => {
    const [, until] = /"until":\s*"([^"]+)"/.exec(readFileSync(join(folder, 'tuning.json'), 'utf8')) ?? []
    expect(until).toBe(SAMPLE_AT)
  })

  it('is later than everything that happened in it, so no page says that something was in the future', () => {
    expect(files.length).toBeGreaterThan(500)
    expect(files.flatMap(newerThanTheSample).slice(0, 10)).toEqual([])
  })
})
