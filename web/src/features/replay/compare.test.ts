import { describe, expect, it } from 'vite-plus/test'
import { differencesOf, pairSteps } from './compare'
import { line, replay, request, step } from './testData'

const open = step({ name: 'Navigate', target: '/cart', start_ms: 0, end_ms: 100 })
const fill = step({ name: 'Fill', target: 'note', start_ms: 100, end_ms: 200 })
const pay = step({ name: 'Click', target: 'pay', start_ms: 200, end_ms: 300 })
const paid = step({ kind: 'assert', name: 'Expect', target: 'status', start_ms: 300, end_ms: 400 })

const at = (port: number) => step({ name: 'Navigate', target: `http://127.0.0.1:${port}/` })

const asked = (status: number) =>
  Array.from({ length: 900 }, (_, i) => request({ url: `http://a.test/${'x'.repeat(i)}`, status }))

const between = (here: Parameters<typeof replay>[0], there: Parameters<typeof replay>[0]) =>
  differencesOf(replay(here), replay(there), () => 1, 'attempt 1').map(
    (d) => `${d.step} ${d.text}: ${d.detail}`,
  )

describe('the same step in two attempts', () => {
  it('is found by its name, its target and its place among equal ones', () => {
    expect(pairSteps([open, pay, pay], [open, fill, pay, pay])).toEqual([1, 3, 4])
    expect(pairSteps([open, fill], [open])).toEqual([1, 0])
  })

  it('may carry another number, but not lie in another group', () => {
    expect(pairSteps([at(4173)], [at(4174)])).toEqual([1])
    const group = step({ kind: 'group', name: 'Pay', target: '' })
    expect(pairSteps([group, { ...pay, parent: 1 }], [pay])).toEqual([0, 0])
  })
})

describe('the differences between two attempts', () => {
  it('are none for attempts that went the same way', () => {
    const same = {
      steps: [open, pay],
      requests: [request()],
      console: [line({ level: 'error', text: 'x 1' })],
    }
    expect(between(same, { ...same, console: [line({ level: 'error', text: 'x 2' })] })).toEqual([])
  })

  it('say where the result changed, once for a step and its groups', () => {
    const group = step({ kind: 'group', name: 'Pay', target: '', end_ms: 400 })
    const inner = { ...paid, parent: 1 }
    const failed = [
      { ...group, error: 'no' },
      { ...inner, error: 'no' },
    ]
    expect(between({ steps: failed }, { steps: [group, inner] })).toEqual([
      '2 Expect status: Failed here, passed in attempt 1',
    ])
    expect(between({ steps: [group, inner] }, { steps: failed })).toEqual([
      '2 Expect status: Passed here, failed in attempt 1',
    ])
  })

  it('name a step that only one of them has, and fold the steps after an early end', () => {
    expect(between({ steps: [open, fill, pay] }, { steps: [open, pay] })).toEqual([
      '2 Fill note: Not in attempt 1',
    ])
    expect(between({ steps: [open, pay] }, { steps: [open, fill, pay] })).toEqual([
      '1 Fill note: Only in attempt 1',
    ])
    expect(between({ steps: [open, fill, pay, paid] }, { steps: [open] })).toEqual([
      '2 3 more steps: Not in attempt 1, which ended before',
    ])
    expect(between({ steps: [open] }, { steps: [open, fill, pay, paid] })).toEqual([
      '1 3 more steps: Only in attempt 1, after the last step here',
    ])
  })

  it('tell a step that took much longer, not one that took a little longer', () => {
    const slow = { ...pay, end_ms: 1400 }
    expect(between({ steps: [slow] }, { steps: [pay] })).toEqual([
      '1 Click pay: 1.2s here, 100ms in attempt 1',
    ])
    expect(between({ steps: [{ ...pay, end_ms: 600 }] }, { steps: [pay] })).toEqual([])
  })

  it('tell an answer of the network and an error of the console the other one did not get', () => {
    const poll = request({ url: 'http://shop.test:4173/pay/1' })
    const there = { requests: [{ ...poll, url: 'http://shop.test:4174/pay/1' }] }
    const here = { requests: [poll, { ...poll, status: 503 }, { ...poll, status: 503 }] }
    expect(between(here, there)).toEqual(['1 GET http://shop.test:4173/pay/1: 503 here, 200 in attempt 1'])
    expect(between({ console: [line({ level: 'error', text: 'boom' }), line({ text: 'new' })] }, {})).toEqual(
      ['1 boom: Not in attempt 1'],
    )
  })

  it('stop at a number a person can read', () => {
    expect(between({ requests: asked(500) }, { requests: asked(200) })).toHaveLength(200)
  })
})
