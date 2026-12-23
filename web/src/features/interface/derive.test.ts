import { describe, expect, it } from 'vite-plus/test'
import {
  byNeed,
  byRule,
  controlFacets,
  controlTitle,
  doubtsOf,
  elementText,
  kindOf,
  layerOf,
  linkedFrom,
  matchesControl,
  matchesProblem,
  moveOf,
  noBaseText,
  placeText,
  pullLine,
  roleText,
  ruleTexts,
  severitiesIn,
  severityCounts,
  shareOf,
  shareText,
  viewTitle,
  viewWords,
  worstViews,
} from './derive'
import { control, problem, pullRun, rule, viewRow } from './testData'

describe('a share in words', () => {
  it('never rounds a used control away nor an unused one', () => {
    expect(shareText(shareOf({ controls: 1000, used: 3 }))).toBe('0.3%')
    expect(shareText(shareOf({ controls: 1000, used: 999 }))).toBe('99.9%')
    expect(shareText(shareOf({ controls: 100_000, used: 99_999 }))).toBe('99.9%')
    expect(shareText(shareOf({ controls: 2, used: 1 }))).toBe('50%')
    expect(shareText(shareOf({ controls: 2, used: 0 }))).toBe('0%')
    expect(shareText(shareOf({ controls: 2, used: 2 }))).toBe('100%')
  })

  it('is unknown without a control, not zero', () => {
    expect(shareOf({ controls: 0, used: 0 })).toBeNull()
    expect(shareOf(null)).toBeNull()
    expect(shareText(null)).toBe('not available')
  })

  it('tells how far it moved, and nothing when nobody would see it', () => {
    expect(moveOf({ controls: 100, used: 40 }, { controls: 100, used: 32 })).toEqual({
      by: '8.0',
      text: '8.0 points',
      way: 'up',
    })
    expect(moveOf({ controls: 100, used: 10 }, { controls: 100, used: 40 })).toEqual({
      by: '30',
      text: '30 points',
      way: 'down',
    })
    expect(moveOf({ controls: 5000, used: 100 }, { controls: 5000, used: 101 })).toBeNull()
    expect(moveOf(null, { controls: 1, used: 1 })).toBeNull()
    expect(moveOf({ controls: 1, used: 1 }, undefined)).toBeNull()
  })
})

describe('a control in words', () => {
  it('is called by its name, else by what is known of it', () => {
    expect(controlTitle(control())).toBe('Pay')
    expect(controlTitle(control({ name: '', to: '/help' }))).toBe('/help')
    expect(controlTitle(control({ name: '', test_id: 'pay' }))).toBe('pay')
    expect(controlTitle(control({ name: '', selector: 'nav > a' }))).toBe('nav > a')
    expect(controlTitle(control({ name: '' }))).toBe('Without a name')
  })

  it('stands on the page, in a part of it or in a dialog', () => {
    expect(placeText(control())).toBe('the page')
    expect(placeText(control({ in: 'navigation' }))).toBe('the navigation')
    expect(placeText(control({ in: 'alertdialog Delete it?' }))).toBe('Dialog Delete it?')
    expect(layerOf(control({ in: 'banner' }))).toBe('')
    expect(layerOf(control({ in: 'menu' }))).toBe('menu')
    expect(layerOf(control({ in: 'constructor' }))).toBe('constructor')
  })

  it('has a kind and a role that a person can read, also for a word nobody knows', () => {
    expect(['button', 'searchbox', 'menuitemradio', 'tab', 'generic', 'toString'].map(kindOf)).toEqual([
      'button',
      'field',
      'menu',
      'menu',
      'other',
      'other',
    ])
    expect(roleText('generic')).toBe('tab stop without a role')
    expect(roleText('toString')).toBe('toString')
  })
})

describe('the list of controls', () => {
  const fresh = control({ id: 'fresh', state: 'new' })
  const lost = control({ id: 'lost', state: 'known', lost: true })
  const idle = control({ id: 'idle', state: 'known', in: 'dialog Help', role: 'link' })
  const used = control({ id: 'used', state: 'new', tests: 2, view: '', views: 3 })
  const all = [used, idle, lost, fresh]
  const kept = (f: Parameters<typeof matchesControl>[1]) =>
    all.filter((c) => matchesControl(c, f)).map((c) => c.id)

  it('begins with what needs a test most', () => {
    expect(byNeed(all).map((c) => c.id)).toEqual(['fresh', 'lost', 'idle', 'used'])
  })

  it('takes one of several states, and every other filter with it', () => {
    expect(kept({ state: ['new', 'lost'] })).toEqual(['used', 'lost', 'fresh'])
    expect(kept({ state: ['new'], place: ['shared'] })).toEqual(['used'])
    expect(kept({ kind: ['link'] })).toEqual(['idle'])
    expect(kept({ place: ['layer'] })).toEqual(['idle'])
    expect(kept({ q: 'HELP link' })).toEqual(['idle'])
    expect(kept({ state: ['nonsense'] })).toEqual([])
    expect(kept({})).toHaveLength(4)
  })

  it('offers only the filters that some control has', () => {
    expect(controlFacets([idle, used])).toEqual({
      state: ['unused', 'new', 'used'],
      kind: ['button', 'link'],
      place: ['shared', 'layer'],
    })
  })
})

describe('the list of views', () => {
  it('begins with new controls without a test, then the smallest share', () => {
    const rows = [
      viewRow({ view: '/none', controls: 0, used: 0 }),
      viewRow({ view: '/half', controls: 4, used: 2 }),
      viewRow({ view: '/new', controls: 4, used: 3, untested: 1 }),
      viewRow({ view: '/idle', controls: 4, used: 0 }),
    ]
    expect(worstViews(rows).map((v) => v.view)).toEqual(['/new', '/idle', '/half', '/none'])
  })

  it('names a view by what tells its address from the others', () => {
    expect(viewTitle('#/run/:owner/:repo/:run/:attempt?tab=tests&tool=interface')).toBe(
      'Run, tests, interface',
    )
    expect(viewTitle('/orders/:id/refunds')).toBe('Orders, refunds')
    expect(viewTitle('/checkout/gift-card')).toBe('Checkout, gift card')
    expect(viewTitle('cart')).toBe('Cart')
  })

  it('keeps a parameter that ends the path, which alone tells the view from its list', () => {
    expect(viewTitle('/orders')).toBe('Orders')
    expect(viewTitle('/orders/:id')).toBe('Orders :id')
    expect(viewTitle('#/e2e/:owner/:repo/test/:test')).toBe('E2e, test :test')
    expect(viewTitle('/:slug')).toBe('Page :slug')
  })

  it('names the first page of an application, which has no word in its address', () => {
    expect(['/', '#/', '#!/', ''].map(viewTitle)).toEqual(Array(4).fill('Start page'))
    expect(viewTitle('/?step=2')).toBe('Start page, step 2')
  })

  it('says what a choice is about when its value is no word', () => {
    expect(viewTitle('/orders?open=true&page=3&customer=:id')).toBe('Orders, open, page 3, customer')
  })

  it('leaves the name of a host as it is', () => {
    expect(viewTitle('admin.example/users')).toBe('admin.example, users')
    expect(viewWords('/help')).toBe('help')
  })

  it('says where a view that nobody opened is linked from', () => {
    expect(linkedFrom({ view: '/help', from: ['/'] })).toBe('Linked from Start page')
    expect(linkedFrom({ view: '/help', from: ['/a', '/', '/b'] })).toBe('Linked from A and 2 more views')
    expect(linkedFrom({ view: '/help', from: [] })).toBe('A link leads there')
  })
})

const found = (q: string) => matchesProblem(problem(), 'Text must have enough contrast', { q })

describe('accessibility problems', () => {
  it('are found by the title of their rule, the element and the view', () => {
    expect([found('contrast'), found('pay cart'), found('/help')]).toEqual([true, true, false])
    expect(matchesProblem(problem({ state: 'known' }), '', { state: ['new'] })).toBe(false)
  })

  it('keep the words of the tools and say when one gave none', () => {
    const rated = [{ severity: 'minor' }, { severity: null }, { severity: 'critical' }] as const
    expect(severitiesIn(rated)).toEqual(['critical', 'minor'])
    expect(
      severityCounts([
        { severity: 'serious', count: 2 },
        { severity: null, count: 1 },
      ]),
    ).toBe('2 serious, 1 not rated')
  })

  it('have texts also when the rule is only known by its id', () => {
    const texts = ruleTexts([rule()])
    expect(texts({ rule: 'color-contrast', tool: 'axe' }).title).toBe('Text must have enough contrast')
    expect(texts({ rule: 'color-contrast', tool: 'pa11y' })).toEqual({
      title: 'color-contrast',
      wcag: [],
      help_url: '',
    })
  })

  it('stay together under their rule, in the order in which each rule comes first', () => {
    const groups = byRule([
      problem({ id: 'a', state: 'new' }),
      problem({ id: 'b', rule: 'label', severity: 'minor' }),
      problem({ id: 'c', state: 'known' }),
    ])
    expect(groups.map((g) => g.problems.map((p) => p.id))).toEqual([['a', 'c'], ['b']])
    expect(groups.map((g) => [g.severity, g.state])).toEqual([
      ['serious', null],
      ['minor', null],
    ])
  })

  it('name the element, else its place, else the page', () => {
    expect(elementText(problem())).toBe('button “Pay”')
    expect(elementText(problem({ name: '', selector: '#pay' }))).toBe('#pay')
    expect(elementText(problem({ name: '', role: '' }))).toBe('the page itself')
  })
})

describe('what may be missing', () => {
  it('is said once for each reason, with the shard by its number', () => {
    const facts = { base: null, no_base: '', gaps: ['still_running', 'failed_tests'], notes: [], sources: [] }
    const { lacking, said } = doubtsOf(facts, { total: 4, reported: [1, 4], missing: [2, 3] })
    expect(lacking).toBe(true)
    expect(said).toHaveLength(2)
    expect(said[0]).toBe('Shards 2, 3 of 4 left no file about the interface.')
    expect(doubtsOf({ ...facts, gaps: [] })).toEqual({ lacking: false, said: [] })
  })

  it('is no warning when all is there and only something is worth knowing', () => {
    const facts = { base: null, no_base: '', gaps: ['failed_tests'], notes: [], sources: [] }
    expect(doubtsOf(facts)).toEqual({ lacking: false, said: [expect.stringMatching(/^Some tests failed/)] })
  })

  it('has a sentence for each reason that a run has no base', () => {
    const texts = ['no_run', 'no_report', 'unread', 'not_listed'].map(noBaseText)
    expect(new Set(texts).size).toBe(4)
  })
})

describe('the sentence about a pull request', () => {
  it('counts what needs a look and leaves out what does not', () => {
    const line = pullLine(
      pullRun({
        change: { fresh: 5, untested: 2, lost: 0 },
        accessibility: { fresh: 1, known: 0, unknown: 0, fixed: 0 },
      }),
    )
    expect(line).toEqual({
      text: '2 new controls without a test, 1 new accessibility problem',
      tone: 'warn',
      compared: true,
    })
    expect(pullLine(pullRun({ change: { fresh: 0, untested: 0, lost: 1 } }))?.text).toBe(
      '1 control lost the last test',
    )
  })

  it('says that nothing is new only about what was compared', () => {
    expect(pullLine(pullRun())?.text).toBe('No new control without a test, no new accessibility problem')
    expect(pullLine(pullRun({ accessibility: null }))?.text).toBe('No new control without a test')
  })

  it('tells what is there when nothing could be compared, and is silent without files', () => {
    const alone = pullRun({ change: null, accessibility: null, base: null })
    expect(pullLine(alone)).toEqual({
      text: '50% of the controls in use, 3 accessibility problems',
      tone: 'neutral',
      compared: false,
    })
    expect(pullLine({ ...alone, total: null, problems: null })).toBeNull()
  })
})
