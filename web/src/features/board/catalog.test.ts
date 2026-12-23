import { describe, expect, it } from 'vite-plus/test'
import { groups, matching, panelOf, panels, panelsOf } from './catalog'

const names = (list: readonly { id: string }[]): string[] => list.map((p) => p.id)

describe('the panels of the gallery', () => {
  it('are each in one group that has a tab', () => {
    const shown = groups.flatMap((g) => names(panelsOf(g.value)))
    expect(shown.toSorted()).toEqual(Object.keys(panels).toSorted())
    for (const g of groups) expect(panelsOf(g.value).length, g.label).toBeGreaterThan(0)
  })

  it('say which question they answer', () => {
    for (const [id, p] of Object.entries(panels)) expect(p.asks, id).toMatch(/^[A-Z].+\?$/)
  })

  it('have names that differ where they answer in the same shape', () => {
    const known = Object.values(panels).map((p) => `${p.shape} ${p.title}`)
    expect(new Set(known).size).toBe(known.length)
  })
})

describe('the search of the gallery', () => {
  it('finds a panel by its name before one by its question', () => {
    const found = names(matching('failure rate'))
    expect(found.slice(0, 2)).toEqual(['failure-rate', 'failure-trend'])
  })

  it('needs every word, wherever it stands', () => {
    expect(names(matching('open requests')).toSorted()).toEqual(['open-prs', 'pr-count'])
    expect(matching('failure penguin')).toEqual([])
  })

  it('finds the panels of a group by its name', () => {
    expect(names(matching('WAITING'))).toEqual(expect.arrayContaining(['wait', 'wait-trend', 'in-flight']))
  })
})

describe('a panel this version does not have', () => {
  it('is not taken for a property that every object has', () => {
    expect(panelOf('constructor')).toBeUndefined()
  })
})
