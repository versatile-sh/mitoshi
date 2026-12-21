import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Steps } from './Steps'
import { attempt, e2eStep as step } from './testData'
import type { E2EStep } from './types'

const draw = (steps: E2EStep[], cut = 0): string =>
  renderToStaticMarkup(<Steps attempt={attempt({ steps, steps_cut: cut })} />)

const groups = (out: string): string[] =>
  [...out.matchAll(/<button[^>]*aria-expanded="(true|false)"[^>]*>(.*?)<\/button>/g)].map((m) => {
    const name = (m[2] ?? '').replace(/<span[^>]*aria-hidden[^>]*>.*?<\/span>/g, '').replace(/<[^>]*>/g, '')
    return `${name}: ${m[1] === 'true' ? 'open' : 'closed'}`
  })

describe('Steps', () => {
  it('opens the way to the failed step and folds the hooks and what passed', () => {
    const out = draw([
      step('Before Hooks'),
      step('Fixture page', 1),
      step('Create page', 2),
      step('Pay', 0, true),
      step('Click', 1),
      step('Expect', 1, true),
      step('After Hooks'),
      step('Close', 1),
    ])
    expect(groups(out)).toEqual([
      'Before Hooks, 2 steps inside: closed',
      'Fixture page, 1 step inside: closed',
      'Pay, 2 steps inside: open',
      'After Hooks, 1 step inside: closed',
    ])
    expect(out).toMatch(/data-failed-step=""[^>]*>(?:(?!e2e-step-row).)*Expect/)
  })

  it('folds every group of an attempt that passed', () => {
    const out = draw([step('Before Hooks'), step('Create page', 1), step('Open')])
    expect(groups(out)).toEqual(['Before Hooks, 1 step inside: closed'])
    expect(out).not.toContain('data-failed-step')
  })

  it('gives no button to a step with nothing inside, and says a failure in words', () => {
    const out = draw([step('Open'), step('Pay', 0, true)])
    expect(groups(out)).toEqual([])
    expect(out.match(/aria-label="Failed"/g)).toHaveLength(1)
  })

  it('says how many steps the server left out', () => {
    expect(draw([step('Open')], 3)).toContain('3 more steps were left out.')
  })
})
