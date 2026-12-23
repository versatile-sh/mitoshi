import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { LockedResources } from './LockedResources'

vi.stubGlobal('location', { pathname: '/', search: '' })

describe('LockedResources', () => {
  const out = renderToStaticMarkup(<LockedResources repo="o/a" />)

  describe('when the run has no sampler data', () => {
    it('says the resources are unavailable and why', () => {
      expect(out).toContain('Runner resources unavailable')
      expect(out).toContain('ran the sampler step')
    })

    it('offers the AI prompt and keeps the docs link', () => {
      expect(out).toContain('Copy for AI')
      expect(out).toContain('How to add it')
    })

    it('hides the dimmed placeholders from assistive tech', () => {
      expect(out).toMatch(/class="run-res-ghost"[^>]*aria-hidden="true"/)
    })
  })
})
