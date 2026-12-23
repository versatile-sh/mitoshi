import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import demoStorage from '../../../public/demo/tuning/storage/vtc.json'
import { createStore } from '../../app/store'
import { artifactsNote, readStorage, type Artifacts, type CachePay } from './storage'
import { PaysPanel } from './StorageView'

beforeEach(() => {
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

afterEach(() => {
  vi.unstubAllGlobals()
})

const report = readStorage(demoStorage)

const job = (name: string, netS: number | null): CachePay => ({
  workflow: 'ci',
  job: name,
  runner: 'linux',
  jobs: 9,
  restoreS: 4,
  saveS: 1,
  withS: netS === null ? null : 10,
  withoutS: netS === null ? null : 60,
  hitPct: netS === null ? null : 80,
  netS,
})

const drawn = (pays: CachePay[]): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <PaysPanel data={{ ...report, pays }} size="grow" />
    </Provider>,
  )

describe('whether a cache pays', () => {
  it('says once why some jobs have no verdict', () => {
    const html = drawn([job('lint', null), job('unit', 35), job('build', null)])
    expect(html).toContain('2 jobs are not known: their runs do not show both a hit and a miss')
    expect(html.match(/both a hit and a miss/g)).toHaveLength(1)
    expect(html.indexOf('>unit<')).toBeLessThan(html.indexOf('>lint<'))
  })
  it('says it of one job in the singular', () => {
    expect(drawn([job('unit', null)])).toContain('One job is not known: its runs do not show')
  })
  it('says nothing when every job has a verdict', () => {
    expect(drawn([job('unit', 35), job('lint', -8)])).not.toContain('not known')
  })
  it('has a verdict for most jobs of the sample', () => {
    const known = report.pays.filter((p) => p.netS !== null)
    expect(known.length).toBeGreaterThan(report.pays.length / 2)
    expect(known.some((p) => (p.netS ?? 0) < 0)).toBe(true)
  })
})

const kept = (sizeBytes: number, keptBytes: number, whole = true): Artifacts => ({
  count: 4200,
  listed: 166,
  whole,
  sizeBytes,
  days: 14,
  families: [
    {
      name: 'timings',
      entries: 166,
      sizeBytes,
      largestBytes: sizeBytes,
      retentionDays: 90,
      perDayBytes: 1,
      keptBytes,
    },
  ],
})

describe('the artifacts of a repository', () => {
  it('say what they settle at, so a change can free more than they take today', () => {
    expect(artifactsNote(kept(400 * 1024 ** 2, 1024 ** 3))).toBe('166 artifacts, settling at 1.0 GB')
  })
  it('say only their number once they are as large as they get', () => {
    expect(artifactsNote(kept(1024 ** 3, 1024 ** 3))).toBe('166 artifacts')
    expect(artifactsNote(kept(1024 ** 3, 1024 ** 3, false))).toBe('166 artifacts of 4,200, the newest')
  })
})
