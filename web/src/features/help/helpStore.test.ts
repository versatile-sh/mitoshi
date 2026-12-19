import { afterEach, describe, expect, it } from 'vite-plus/test'
import { closeHelp, openHelp, readHelp, setHelpGuide } from './helpStore'

describe('help drawer side', () => {
  afterEach(() => closeHelp())

  describe('when a control on the right opens it', () => {
    it('slides in from the end edge', () => {
      openHelp()
      expect(readHelp().side).toBe('end')
    })
  })

  describe('when the sidebar docs button opens it', () => {
    it('slides in from the start edge', () => {
      openHelp({ view: 'guide', side: 'start' })
      expect(readHelp().side).toBe('start')
    })

    it('keeps that edge while the reader switches guides', () => {
      openHelp({ view: 'guide', side: 'start' })
      setHelpGuide('04-sampler-action')
      expect(readHelp().side).toBe('start')
    })
  })
})
