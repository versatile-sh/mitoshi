import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { QuarantineButton } from './Quarantining'
import type { Quarantine } from './types'

const reader = vi.hoisted(() => ({ config: {} as Record<string, unknown> }))

vi.mock('../../app/config', async (original) => ({
  ...(await original<typeof import('../../app/config')>()),
  useConfig: () => reader.config,
}))

const held: Quarantine = { repo: 'o/r', suite: 'pkg/net', name: 'TestRetry', actor: 'ana', at: '2026-12-01' }

const draw = (config: Record<string, unknown>, entry: Quarantine | null = null): string => {
  reader.config = config
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <QuarantineButton
        target={{ repo: 'o/r', suite: 'pkg/net', name: 'TestRetry', stack: 'go' }}
        held={entry}
      />
    </Provider>,
  )
}

describe('the quarantine of a test', () => {
  it.each([
    ['on the server of one person', { mode: 'local' }, false],
    ['for an admin of a team', { mode: 'server', roles: ['admin'] }, false],
    ['for another member', { mode: 'server', roles: ['member'] }, true],
    ['in the demo', { mode: 'demo' }, true],
  ])('is open %s or says why not', (_, config, closed) => {
    expect(draw(config).includes('disabled=""')).toBe(closed)
  })

  it('is lifted while it holds, and can be given again once it ended', () => {
    expect(draw({ mode: 'local' }, held)).toContain('>Lift quarantine<')
    expect(draw({ mode: 'local' }, { ...held, expired: true })).toContain('>Quarantine<')
    expect(draw({ mode: 'local' })).toContain('>Quarantine<')
  })
})
