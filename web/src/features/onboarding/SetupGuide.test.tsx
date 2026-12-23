import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { SetupGuide } from './SetupGuide'
import { SetupSteps } from './SetupSteps'
import type { Step } from './steps'
import type { Setup } from './useSetup'

const now = vi.hoisted((): { setup: Setup | null } => ({ setup: null }))

vi.mock('./useSetup', () => ({ useSetup: () => now.setup }))
vi.mock('./StepBodies', () => ({ StepBody: () => null }))
vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => '',
}))
vi.mock('../../lib/externalStore', async (original) => ({
  ...(await original<typeof import('../../lib/externalStore')>()),
  useExternalStore: <T,>(store: { get: () => T }) => store.get(),
}))

vi.stubGlobal('location', { pathname: '/', search: '' })

const step = (id: Step['id'], done: boolean): Step => ({ id, title: id, detail: '', done, manual: false })

const setupOf = (settled: boolean, followed: string[] = []): Setup => {
  const setup: Setup = {
    steps: [step('github', true), step('follow', false), step('sampler', false)],
    settled,
    recheck: () => undefined,
    facts: {
      mode: 'server',
      github: { kind: 'unknown' },
      signedIn: false,
      followed,
      sampled: { kind: 'no-runs' },
      localRepos: [],
      confirmed: [],
    },
  }
  now.setup = setup
  return setup
}

const draw = (node: React.ReactNode): string =>
  renderToStaticMarkup(<Provider store={createStore()}>{node}</Provider>)

describe('SetupSteps', () => {
  describe('while the facts are still loading', () => {
    it('opens no step', () => {
      expect(draw(<SetupSteps setup={setupOf(false)} onFinish={() => {}} />)).not.toContain(
        'aria-expanded="true"',
      )
    })
  })

  describe('once the facts have settled', () => {
    it('opens the first step that is not done', () => {
      const html = draw(<SetupSteps setup={setupOf(true)} onFinish={() => {}} />)
      expect(html.match(/aria-expanded="true"/g)).toHaveLength(1)
      expect(html).toMatch(/su-step is-open[^>]*>[\s\S]*?follow/)
    })
  })
})

describe('SetupGuide', () => {
  describe('with followed repositories', () => {
    it('is one line over the dashboard, whose button opens the steps beside it', () => {
      setupOf(true, ['o/r'])
      const html = draw(<SetupGuide />)
      expect(html).toContain('aria-haspopup="dialog"')
      expect(html).not.toContain('su-steps')
    })
  })
})
