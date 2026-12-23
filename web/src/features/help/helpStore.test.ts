import { afterEach, describe, expect, it } from 'vite-plus/test'
import { closeHelp, findHelp, openHelp, readHelp, setHelpGuide, setHelpView, showInHelp } from './helpStore'

afterEach(() => closeHelp())

describe('help drawer side', () => {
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

describe('what is looked for in Help', () => {
  it('shows its results while something is typed, and the view before them when the field is empty', () => {
    openHelp({ view: 'glossary' })
    findHelp('sla')
    findHelp('slack')
    expect(readHelp()).toMatchObject({ view: 'results', find: 'slack' })
    findHelp('')
    expect(readHelp()).toMatchObject({ view: 'glossary', find: '' })
  })

  it('stays in the field when a result opens, and the result stays when the field is emptied', () => {
    openHelp()
    findHelp('slack')
    showInHelp({ view: 'guide', guide: '21-alerting', anchor: 'connect-slack' })
    expect(readHelp()).toMatchObject({ view: 'guide', guide: '21-alerting', find: 'slack' })
    findHelp('')
    expect(readHelp()).toMatchObject({ view: 'guide', anchor: 'connect-slack' })
  })

  it('goes back to what was open when only spaces are left', () => {
    openHelp()
    findHelp('a')
    findHelp(' ')
    expect(readHelp().view).toBe('page')
  })

  it('opens Help with its results, and with nothing in the field the next time', () => {
    openHelp({ find: 'slack' })
    expect(readHelp()).toMatchObject({ open: true, view: 'results', find: 'slack' })
    openHelp()
    expect(readHelp()).toMatchObject({ view: 'page', find: '' })
  })

  it('counts each time a place is asked for, so that the same one is shown again', () => {
    openHelp({ view: 'guide', guide: '21-alerting', anchor: 'rules' })
    const { turn } = readHelp()
    setHelpView('page')
    expect(readHelp().turn).toBe(turn)
    setHelpGuide('21-alerting', 'rules')
    expect(readHelp().turn).toBe(turn + 1)
  })
})
