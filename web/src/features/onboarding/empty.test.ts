import { describe, expect, it } from 'vite-plus/test'
import { closeHelp, readHelp } from '../help/helpStore'
import { docsAction, routeAction } from './empty'

describe('docsAction', () => {
  it('links an external documentation page with its anchor', () => {
    expect(docsAction('CONFIG.md', 'Read the cost settings', '#cost')).toEqual({
      kind: 'link',
      href: 'https://github.com/versatile-sh/mitoshi/blob/main/docs/CONFIG.md#cost',
      label: 'Read the cost settings',
      external: true,
    })
  })

  it('opens a guide in Help at its chapter', () => {
    const action = docsAction('guide/25-ci-cost.md', 'How a budget is set', '#the-budget-of-a-month')
    if (action.kind === 'button') action.onClick()
    expect(action.kind).toBe('button')
    expect(readHelp()).toMatchObject({
      open: true,
      view: 'guide',
      guide: '25-ci-cost',
      anchor: 'the-budget-of-a-month',
    })
    closeHelp()
  })
})

describe('routeAction', () => {
  it('links a portal route', () => {
    expect(routeAction({ name: 'settings', tab: 'detectors' }, 'Open detector settings')).toEqual({
      kind: 'link',
      href: '/settings/detectors',
      label: 'Open detector settings',
    })
  })
})
