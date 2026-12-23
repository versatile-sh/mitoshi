import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { ShownPlaceProvider } from '../../app/route'
import { createStore } from '../../app/store'
import { IdleScope } from '../fleet/firstRead'
import { NoRuns, NothingInRange, useWidenAction } from './empty'

const address = vi.hoisted(() => ({ search: '' }))
let idle: string[] | null = null

vi.mock('../../app/urlState', async (original) => ({
  ...(await original<typeof import('../../app/urlState')>()),
  useSearch: () => address.search,
}))

beforeEach(() => {
  idle = null
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

const none = <NothingInRange title="No run" why="None." />

const Wider = () => <output>{useWidenAction() ? 'a wider range' : 'nothing wider'}</output>

const shown = (place: string, search: string, panel = none): string => {
  address.search = search
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'server', repos: ['acme/web'] }}>
        <ShownPlaceProvider value={place}>
          <IdleScope value={idle}>{panel}</IdleScope>
        </ShownPlaceProvider>
      </ConfigProvider>
    </Provider>,
  )
}

const buttons = (place: string, search: string): string[] =>
  [...shown(place, search).matchAll(/<button[^>]*>(?:<span[^>]*>)?([^<]+)/g)].map((m) => m[1] ?? '')

describe('a page with nothing in the range', () => {
  it('offers a wider range', () => {
    expect(buttons('/trends', 'range=7d')).toEqual(['Show the last 30 days'])
  })

  it('offers nothing when the range is the widest', () => {
    expect(buttons('/trends', 'range=30d')).toEqual([])
  })

  it('offers first to clear what narrows it', () => {
    expect(buttons('/trends', 'range=7d&var-repo=acme%2Fweb')).toEqual([
      'Clear the filter',
      'Show the last 30 days',
    ])
    expect(buttons('/trends', 'range=30d&var-repo=acme%2Fweb&var-workflow=ci')).toEqual(['Clear the filters'])
  })

  it('says nothing of a filter it does not obey', () => {
    expect(buttons('/queue', 'range=30d&var-workflow=ci')).toEqual([])
    expect(buttons('/trends', 'range=30d&var-repo=acme%2Fweb&var-repo=acme%2Fapi')).toEqual([])
  })

  describe('when no workflow ever ran in what it shows', () => {
    it('says so, and leads to the place where the first one starts', () => {
      idle = ['acme/web']
      const html = shown('/trends', 'range=7d')
      expect(html).toContain('No workflow has run here yet')
      expect(html).toContain('GitHub has no run of acme/web.')
      expect(html).toContain('href="https://github.com/acme/web/actions"')
      expect(html).toContain('See an example')
      expect(html).not.toContain('Show the last 30 days')
      expect(shown('/r/acme/web', '', <NoRuns repo="acme/web" />)).toContain('GitHub has no run of acme/web.')
    })

    it('leads to the choice of the repositories when there are several', () => {
      idle = ['acme/web', 'acme/api']
      expect(shown('/trends', 'range=7d')).toContain('GitHub has no run of these 2 repositories.')
      expect(buttons('/trends', 'range=7d')).toEqual(['Choose other repositories'])
    })

    it('offers to show the other repositories again where it shows one of them alone', () => {
      idle = ['acme/web']
      const alone = shown('/trends', 'range=7d&var-repo=acme%2Fweb')
      expect(alone).toContain('GitHub has no run of acme/web.')
      expect(alone).toContain('Clear the filter')
    })

    it('has no panel offer a wider range', () => {
      expect(shown('/tests', 'range=7d', <Wider />)).toContain('a wider range')
      idle = ['acme/web']
      expect(shown('/tests', 'range=7d', <Wider />)).toContain('nothing wider')
    })

    it('leaves it to the panel beside', () => {
      idle = ['acme/web']
      const html = shown('/trends', 'range=7d', <NothingInRange title="All is well" why="None." beside />)
      expect(html).toContain('All is well')
      expect(html).not.toContain('<button')
    })
  })
})
