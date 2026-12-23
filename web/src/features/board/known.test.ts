import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { beforeEach, describe, expect, it } from 'vite-plus/test'
import { readVariables, type Variables } from '../../app/variables'
import type { ExtensionPanel } from '../extensions/types'
import { groups, leftOutOf, panels, type PanelInfo } from './catalog'
import { drawnAs, matching, noteExtensions, onlyOf, panelOf, panelsOf } from './known'

const FEATURES = join(import.meta.dirname, '..')

const names = (list: readonly { id: string }[]): string[] => list.map((p) => p.id)

const own = Object.entries<PanelInfo>(panels)

const filters = (search: string): Variables => readVariables(search)

const leftOut = (id: string, search: string): string[] => {
  const info = panelOf(id)
  return info ? leftOutOf(info, filters(search)) : ['no such panel']
}

const codeOfPages = (): string =>
  readdirSync(FEATURES, { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.tsx') && !f.startsWith('board/') && !f.endsWith('.test.tsx'))
    .map((f) => readFileSync(join(FEATURES, f), 'utf8'))
    .join('\n')

beforeEach(() => noteExtensions([]))

describe('the panels of the gallery', () => {
  it('are each in one group that has a tab', () => {
    const shown = groups.flatMap((g) => names(panelsOf(g.value)))
    expect(shown.toSorted()).toEqual(Object.keys(panels).toSorted())
    for (const g of groups)
      if (g.value !== 'extensions') expect(panelsOf(g.value).length, g.label).toBeGreaterThan(0)
  })

  it('say which question they answer', () => {
    for (const [id, p] of own) expect(p.asks, id).toMatch(/^[A-Z].+\?$/)
  })

  it('have names of their own, so that two on one board can be told apart', () => {
    const known = own.map(([, p]) => p.title)
    expect(known.filter((t, i) => known.indexOf(t) !== i)).toEqual([])
  })

  it('are drawn under an id that the code of a page still has', () => {
    const code = codeOfPages()
    const lost = own.filter(([id]) => {
      const only = onlyOf(id)
      const written = [`"${only}"`, `'${only}'`, `}-${only?.replace('tile-', '')}\``]
      return only !== undefined && !written.some((w) => code.includes(w))
    })
    expect(names(lost.map(([id]) => ({ id })))).toEqual([])
  })
})

describe('the search of the gallery', () => {
  it('finds a panel by its name before one by its question', () => {
    expect(names(matching('failure rate')).slice(0, 2)).toEqual(['failure-rate', 'failure-trend'])
  })

  it('needs every word, wherever it stands', () => {
    expect(names(matching('usual wait'))).toEqual(['wait'])
    expect(matching('failure penguin')).toEqual([])
  })

  it('finds the panels of a group by its name', () => {
    expect(names(matching('WAITING'))).toEqual(expect.arrayContaining(['wait', 'queue-load', 'in-flight']))
  })
})

describe('a panel this version does not have', () => {
  it('is not taken for a property that every object has', () => {
    expect(panelOf('constructor')).toBeUndefined()
  })
})

describe('a panel of an extension', () => {
  const costs: ExtensionPanel = {
    id: 'acme:costs',
    title: 'Costs by team',
    extension: 'acme',
    chart: 'table',
    on: ['home'],
    since_s: 0,
  }

  it('is in the gallery while the extension is in force', () => {
    noteExtensions([costs])
    expect(names(panelsOf('extensions'))).toEqual(['acme:costs'])
    expect(panelOf('acme:costs')).toMatchObject({ title: 'Costs by team', shape: 'list' })
    expect(drawnAs('acme:costs')).toBe('x-acme-costs')
    noteExtensions([])
    expect(panelOf('acme:costs')).toBeUndefined()
  })

  it('stays out when it belongs to another page', () => {
    noteExtensions([{ ...costs, on: ['run'] }])
    expect(panelsOf('extensions')).toEqual([])
  })
})

describe('the filters that a panel does not follow', () => {
  it('are none for a panel of Home', () => {
    expect(leftOut('failure-rate', 'var-repo=a/b&var-workflow=ci&var-actor=ana')).toEqual([])
  })

  it('are all but one repository for a panel that asks the server for a sum', () => {
    expect(leftOut('cost-total', 'var-repo=a/b')).toEqual([])
    expect(leftOut('cost-total', 'var-repo=a/b&var-repo=a/c')).toEqual(['repo'])
    expect(leftOut('queue-hours', 'var-repo=a/b&var-branch=main')).toEqual(['branch'])
  })

  it('do not name the repository for a panel that compares all of them', () => {
    expect(leftOut('queue-repos', 'var-repo=a/b&var-event=push')).toEqual(['event'])
  })

  it('are not the one workflow of a panel whose page is narrowed by it', () => {
    expect(leftOut('trends-p50', 'var-repo=a/b&var-workflow=ci')).toEqual([])
    expect(leftOut('tuning-next', 'var-workflow=ci')).toEqual([])
    expect(leftOut('trends-p50', 'var-workflow=ci&var-workflow=lint')).toEqual(['workflow'])
    expect(leftOut('tuning-usage', 'var-repo=a/b&var-workflow=ci')).toEqual(['workflow'])
    expect(leftOut('cost-total', 'var-repo=a/b&var-workflow=ci&var-ref=pr')).toEqual([])
  })

  it('are all but the repository for a budget, which is for every run of it', () => {
    expect(leftOut('cost-budgets', 'var-repo=a/b')).toEqual([])
    expect(leftOut('cost-budgets', 'var-repo=a/b&var-workflow=ci&var-ref=pr')).toEqual(['workflow', 'ref'])
  })
})
