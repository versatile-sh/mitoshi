import { describe, expect, it } from 'vite-plus/test'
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
})

describe('routeAction', () => {
  it('links a portal route', () => {
    expect(routeAction({ name: 'settings', tab: 'detectors' }, 'Open detector settings')).toEqual({
      kind: 'link',
      href: '#/settings/detectors',
      label: 'Open detector settings',
    })
  })
})
