import { readdirSync, readFileSync } from 'node:fs'
import { describe, expect, it, vi } from 'vite-plus/test'
import { toProblem } from '../../lib/problem'
import { isStale, refusal, refusedBar } from './stale'

const refused = (status: number, detail: string) =>
  toProblem({ status, data: { title: 'Conflict', code: 'conflict', status, detail } })

const server = new URL('../../../../internal/server/', import.meta.url)
const clashes = readdirSync(server, { recursive: true, encoding: 'utf8' })
  .filter((file) => file.endsWith('.go') && !file.endsWith('_test.go'))
  .flatMap((file) =>
    [
      ...readFileSync(new URL(file, server), 'utf8').matchAll(
        /StatusConflict, "([^"]+; reload and (?:retry|try again))"/g,
      ),
    ].map((m) => m[1] ?? ''),
  )

describe('isStale', () => {
  it('knows every refusal of the server that asks to read again first', () => {
    expect(clashes.length).toBeGreaterThan(4)
    expect(clashes.filter((detail) => !isStale(refused(409, detail)))).toEqual([])
  })

  it('is false for any other refusal', () => {
    expect(isStale(refused(409, 'the operator has not enabled the assistant'))).toBe(false)
    expect(isStale(refused(422, 'the table changed since you loaded it'))).toBe(false)
    expect(isStale(null)).toBe(false)
  })
})

describe('refusal', () => {
  it('says what to do now, and else what the server says', () => {
    expect(refusal(refused(409, 'the settings were changed by someone else; reload and try again'))).toBe(
      'Somebody else changed the settings at the same moment, so nothing was saved. Try again.',
    )
    expect(refusal(refused(400, 'a name is missing'))).toBe('A name is missing.')
  })
})

describe('refusedBar', () => {
  it('offers to load what the other person saved, and nothing else', () => {
    const [drop, reload] = [vi.fn(), vi.fn()]
    const bar = refusedBar(refused(409, 'the table changed since you loaded it'), { drop, reload })
    expect(bar).toMatchObject({ disabled: true, labels: { drop: 'Load theirs' } })
    bar.onDiscard()
    expect(reload).toHaveBeenCalledOnce()
    expect(drop).not.toHaveBeenCalled()
  })

  it('drops what was typed after any other answer', () => {
    const [drop, reload] = [vi.fn(), vi.fn()]
    const bar = refusedBar(refused(400, 'a price is missing'), { drop, reload })
    expect(bar.problem).toBe('A price is missing.')
    bar.onDiscard()
    expect(drop).toHaveBeenCalledOnce()
    expect(refusedBar(null, { drop, reload }).problem).toBe('')
  })
})
