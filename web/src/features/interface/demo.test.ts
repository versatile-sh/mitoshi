import { describe, expect, it } from 'vite-plus/test'
import fleetBody from '../../../public/demo/interface.json'
import accessBody from '../../../public/demo/run/a11y.json'
import runBody from '../../../public/demo/run/interface.json'
import { createTransport } from '../../api/transport'
import { viewTitle } from './derive'
import { readFleetInterface, readRunAccess, readRunInterface, readViewMap } from './read'

const files = import.meta.glob('../../../public/demo/run/interface/view/*.json', {
  import: 'default',
  eager: true,
})

const maps = new Map(
  Object.entries(files).map(([file, body]) => [file.replace(/.*\/public\//, ''), readViewMap(body)] as const),
)

const fileOf = (view: string): string =>
  createTransport('demo').url({ path: 'run/interface/view', params: { view } })

describe('the sample data of the interface', () => {
  const run = readRunInterface(runBody)
  const access = readRunAccess(accessBody)
  const fleet = readFleetInterface(fleetBody)

  it('has the map of every view in the list, with the same counts', () => {
    expect(run.views.length).toBeGreaterThan(20)
    for (const row of run.views) expect(maps.get(fileOf(row.view))).toMatchObject({ view: row.view, row })
  })

  it('leads somewhere from every view and every rule of the fleet', () => {
    for (const { view } of fleet.views) expect(maps.get(fileOf(view))?.view).toBe(view)
    for (const { id } of fleet.rules)
      expect(access.rules.find((r) => r.id === id)?.problems).toBeGreaterThan(0)
  })

  it('gives every view of the run a name of its own', () => {
    const names = [...run.views, ...run.unopened].map((v) => viewTitle(v.view))
    expect(names.filter((n, i) => names.indexOf(n) !== i)).toEqual([])
  })

  it('has no map that nothing leads to', () => {
    const views = new Set([...run.views, ...fleet.views].map((v) => v.view))
    expect([...maps.values()].map((m) => m.view).filter((v) => !views.has(v))).toEqual([])
  })
})
