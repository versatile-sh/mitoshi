import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { setOrg } from '../../app/workspaceSlice'
import type { AppConfig } from '../../model/types'
import { readFollowed } from './api'
import { useActiveOrg } from './org'

const Shown = () => useActiveOrg()

const shown = (config: Partial<AppConfig>, chosen = ''): string => {
  const store = createStore()
  if (chosen) store.dispatch(setOrg(chosen))
  return renderToStaticMarkup(
    <Provider store={store}>
      <ConfigProvider value={{ mode: 'local', repos: ['ana/notes', 'versatile/app'], ...config }}>
        <Shown />
      </ConfigProvider>
    </Provider>,
  )
}

beforeEach(() => {
  vi.stubGlobal('location', { pathname: '/', search: '' })
})

describe('the organization a page opens in', () => {
  it('is the one the server puts first, not the first of the alphabet', () => {
    expect(shown({ first_owner: 'versatile' })).toBe('versatile')
    expect(shown({})).toBe('ana')
  })

  it('stays the one the person chose', () => {
    expect(shown({ first_owner: 'versatile' }, 'ana')).toBe('ana')
  })

  it('is read again with the list, because the list is not there when the page starts', () => {
    expect(readFollowed({ repos: ['ana/notes'], first_owner: 'versatile', listing: true })).toMatchObject({
      repos: ['ana/notes'],
      firstOwner: 'versatile',
      listing: true,
    })
    expect(readFollowed({ repos: [], first_owner: 7 }).firstOwner).toBe('')
  })
})
