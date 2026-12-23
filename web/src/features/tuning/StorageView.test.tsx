import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import demoStorage from '../../../public/demo/tuning/storage/vtc.json'
import { createStore } from '../../app/store'
import { readStorage, type CachePay } from './storage'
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
})
