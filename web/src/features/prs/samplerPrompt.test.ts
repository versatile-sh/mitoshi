import { describe, expect, it } from 'vite-plus/test'
import { ACTION_REF } from '../onboarding/snippets'
import { SAMPLER_DOCS } from '../run/RunStats'
import { samplerPrompt } from './samplerPrompt'

describe('samplerPrompt', () => {
  describe('with the resource measurements missing', () => {
    const prompt = samplerPrompt('o/r', ['CPU', 'Memory peak', 'Disk I/O'])

    it('names the repository and the measurements it should produce', () => {
      expect(prompt).toContain('the repository o/r')
      expect(prompt).toContain('report CPU, Memory peak, Disk I/O')
    })

    it('carries both sampler steps and the guide', () => {
      expect(prompt).toContain(`- uses: ${ACTION_REF}\n  with:\n    setup-go: "true"`)
      expect(prompt).toContain(`- uses: ${ACTION_REF}\n  if: always()\n  with:\n    command: stop`)
      expect(prompt).toContain(SAMPLER_DOCS)
    })

    it('asks for a branch and a pull request, never a push to the default branch', () => {
      expect(prompt).toContain('never push to the default branch')
      expect(prompt).toContain('open a pull request')
    })
  })

  it('falls back to the three resource names when none is given', () => {
    expect(samplerPrompt('o/r', [])).toContain('report CPU, memory and disk usage')
  })
})
