import { describe, expect, it } from 'vite-plus/test'
import { hasTerm, parseQuery, stringifyQuery, toggleTerm, valuesOf } from './query'

describe('parseQuery', () => {
  it.each([
    ['', []],
    ['   ', []],
    ['timeout', [{ field: null, value: 'timeout', negate: false }]],
    ['level:error', [{ field: 'level', value: 'error', negate: false }]],
    ['-level:info', [{ field: 'level', value: 'info', negate: true }]],
    ['job:"test-shard (1/4)"', [{ field: 'job', value: 'test-shard (1/4)', negate: false }]],
    ['"two words"', [{ field: null, value: 'two words', negate: false }]],
    ['-timeout', [{ field: null, value: 'timeout', negate: true }]],
    ['unknown:thing', [{ field: null, value: 'unknown:thing', negate: false }]],
    ['LEVEL:error', [{ field: 'level', value: 'error', negate: false }]],
    ['key:', [{ field: null, value: 'key:', negate: false }]],
  ])('parses %j', (input, want) => {
    expect(parseQuery(input)).toEqual(want)
  })

  it('reads several terms in order', () => {
    expect(stringifyQuery(parseQuery('repo:vtc  job:"a b" -level:info panic'))).toBe(
      'repo:vtc job:"a b" -level:info panic',
    )
  })
})

describe('toggleTerm', () => {
  it.each([
    ['', 'level', 'error', 'level:error'],
    ['level:error', 'level', 'error', ''],
    ['level:error', 'level', 'warn', 'level:error level:warn'],
    ['panic', 'job', 'build all', 'panic job:"build all"'],
    ['job:"build all" x', 'job', 'Build All', 'x'],
  ] as const)('%j toggles %s=%s to %j', (query, field, value, want) => {
    expect(toggleTerm(query, field, value)).toBe(want)
  })

  it('keeps a negated term apart from the positive one', () => {
    expect(toggleTerm('-level:info', 'level', 'info')).toBe('-level:info level:info')
  })
})

describe('hasTerm', () => {
  it('finds a term case-insensitively', () => {
    expect(hasTerm('Job:"A b"', 'job', 'a B')).toBe(true)
    expect(hasTerm('level:error', 'level', 'warn')).toBe(false)
    expect(hasTerm('-level:error', 'level', 'error')).toBe(false)
    expect(hasTerm('-level:error', 'level', 'error', true)).toBe(true)
  })
})

describe('valuesOf', () => {
  it('lists what a query asks of a field, without what it leaves out', () => {
    expect(valuesOf('job:"build all" job:lint -job:docs level:error', 'job')).toEqual(['build all', 'lint'])
    expect(valuesOf('timeout', 'job')).toEqual([])
  })
})
