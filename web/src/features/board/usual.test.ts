import { describe, expect, it } from 'vite-plus/test'
import { isWithin, MAX_PANES, paneOf, panesOf, readBoard } from '../../lib/board'
import { readPanels } from '../overview/panelConfig'
import { panelOf } from './known'
import { operatorBoard, usualBoard } from './usual'

const boardOfConfig = (panels: unknown[]) => operatorBoard(readPanels({ dashboard: { panels } }))

describe('the board that Mitoshi comes with', () => {
  it('answers how the fleet does, what fails now, and what is slow or waits', () => {
    expect(panesOf(usualBoard).map((p) => p.panel)).toEqual([
      'failure-rate',
      'wait',
      'cost',
      'attention',
      'slowest',
      'open-prs',
    ])
  })

  it('holds only panels that exist, and is a board that can be stored', () => {
    expect(panesOf(usualBoard).every((p) => panelOf(p.panel) !== undefined)).toBe(true)
    expect(isWithin(usualBoard)).toBe(true)
    expect(readBoard(usualBoard)).toEqual(usualBoard)
  })
})

describe('the board of an operator', () => {
  it('is none without panels', () => {
    expect(operatorBoard(readPanels({}))).toBeNull()
  })

  it('keeps the panels in their order and side by side as their spans say', () => {
    const board = boardOfConfig([
      { id: 'all', type: 'repos', span: 12 },
      { id: 'prs', type: 'prs', repo: 'acme/web', span: 8 },
      { id: 'last', type: 'runs', repo: 'acme/web', span: 4 },
    ])
    expect(board && panesOf(board).map((p) => [p.id, p.panel, p.repo])).toEqual([
      ['all', 'repos', undefined],
      ['prs', 'open-prs', 'acme/web'],
      ['last', 'recent-runs', 'acme/web'],
    ])
    expect(board && paneOf(board, 'prs')?.size).toBeCloseTo(2 / 3)
  })

  it('draws every type that a configuration may name', () => {
    const types = ['stat', 'runs', 'trend', 'repos', 'prs']
    const board = boardOfConfig(types.map((type) => ({ id: type, type })))
    expect(board && panesOf(board).filter((p) => panelOf(p.panel) === undefined)).toEqual([])
  })

  it('draws a figure for each metric', () => {
    const metrics = ['running', 'failed_24h', 'success_rate_7d', 'p50_duration', 'open_prs']
    const board = boardOfConfig(metrics.map((metric) => ({ id: metric, type: 'stat', metric, span: 2 })))
    expect(board && panesOf(board).map((p) => panelOf(p.panel)?.shape)).toEqual(metrics.map(() => 'figure'))
  })

  it('shows the first panels of a configuration that has more than a board holds', () => {
    const board = boardOfConfig(
      Array.from({ length: MAX_PANES + 6 }, (_, i) => ({ id: `p${i}`, type: 'runs', span: 4 })),
    )
    expect(board && panesOf(board)).toHaveLength(MAX_PANES)
    expect(board && isWithin(board)).toBe(true)
  })

  it('takes the first of two panels with one id', () => {
    const board = boardOfConfig([
      { id: 'a', type: 'repos' },
      { id: 'a', type: 'runs' },
    ])
    expect(board && panesOf(board).map((p) => p.panel)).toEqual(['repos'])
  })

  it('may name every panel of the gallery, and keeps the place of one that this version does not have', () => {
    const board = boardOfConfig([
      { id: 'days', type: 'cost-days', span: 6 },
      { id: 'team', type: 'acme:costs', span: 6 },
      { id: 'later', type: 'from-a-later-version' },
      { id: 'odd', type: '<b>' },
    ])
    expect(board && panesOf(board).map((p) => p.panel)).toEqual([
      'cost-days',
      'acme:costs',
      'from-a-later-version',
    ])
  })

  it('has the rows of a stack in the place of one panel', () => {
    const board = boardOfConfig([
      { id: 'runs', type: 'runs', span: 6 },
      {
        span: 6,
        stack: [{ id: 'prs', type: 'prs', height: 70 }, { id: 'cost', type: 'cost' }, { stack: [] }],
      },
    ])
    expect(board && panesOf(board).map((p) => [p.id, Math.round(p.size * 100)])).toEqual([
      ['runs', 50],
      ['prs', 70],
      ['cost', 30],
    ])
  })
})
