import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterAll, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import settingsBody from '../../../public/demo/settings.json'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { readFollowed, workspaceApi } from '../workspace/api'
import { readSettings } from './model'
import { RepositoriesTab } from './RepositoriesTab'

beforeEach(() => {
  vi.stubGlobal('location', { pathname: '/', search: '', hostname: 'localhost', href: 'http://localhost/' })
})

afterAll(() => {
  vi.unstubAllGlobals()
})

const shown = async (general: { repos: string[]; found?: string[] }, over = 0): Promise<string> => {
  const doc = readSettings({ ...settingsBody, writable: true, general: { can_follow: true, ...general } })
  if (!doc) throw new Error('fixture does not parse')
  const store = createStore()
  const followed = readFollowed({ repos: [], not_followed: over })
  await store.dispatch(workspaceApi.util.upsertQueryData('fleetRepos', undefined, followed))
  return renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <RepositoriesTab doc={doc} />
      </ConfigProvider>
    </Provider>,
  )
}

describe('Settings, Repositories', () => {
  describe('when nobody named a repository and the token brought some', () => {
    const found = { repos: [], found: ['acme/api', 'acme/web'] }

    it('lists those, and does not say that none is followed', async () => {
      const html = await shown(found)
      expect(html).toContain('Followed through your token')
      expect(html).toContain('acme/web')
      expect(html).toContain('2 repositories')
      expect(html).not.toContain('No repository is followed')
    })

    it('offers no button that would not keep them away', async () => {
      const html = await shown(found)
      expect(html).not.toContain('Unfollow')
      expect(html).toContain('Choose which ones')
    })

    it('says how many the limit leaves out', async () => {
      expect(await shown(found)).not.toContain('left out')
      expect(await shown(found, 100)).toContain('100 more repositories that your token can read are left out')
    })
  })

  describe('when some were named as well', () => {
    it('tells the two apart, and only the named ones can be unfollowed', async () => {
      const html = await shown({ repos: ['ana/notes'], found: ['acme/api', 'acme/web'] })
      expect(html).toContain('Followed by name')
      expect(html).toContain('Followed through your token')
      expect(html.match(/aria-label="Stop following [^"]+"/g)).toEqual([
        'aria-label="Stop following ana/notes"',
      ])
    })
  })

  describe('when nothing is followed', () => {
    it('says so, with the way to follow one', async () => {
      expect(await shown({ repos: [] })).toContain('No repository is followed')
    })
  })
})
