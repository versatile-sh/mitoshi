import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { SetupPage } from './SetupPage'

const html = (props: Parameters<typeof SetupPage>[0]): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <SetupPage {...props} />
    </Provider>,
  )

const onThisMachine = (): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <SetupPage token="abc123" />
      </ConfigProvider>
    </Provider>,
  )

beforeEach(() => vi.stubGlobal('location', { pathname: '/setup', search: '', href: '' }))
afterEach(() => vi.unstubAllGlobals())

describe('SetupPage', () => {
  it('says that there is nothing to set up on a server of this machine, and leads to the app', () => {
    expect(onThisMachine()).toContain('There is nothing to set up here')
    expect(onThisMachine()).toContain('Open Mitoshi')
  })

  describe('without a token in the link', () => {
    const out = html({})

    it('says the link is incomplete instead of asking the server', () => {
      expect(out).toContain('This setup link is incomplete')
    })

    it('shows no step', () => {
      expect(out).not.toContain('Step 1 of 3')
    })
  })

  describe('with a token and no answer yet', () => {
    const out = html({ token: 'abc123-secret-token' })

    it('shows the busy card', () => {
      expect(out).toContain('aria-busy="true"')
    })

    it('never writes the token into the page', () => {
      expect(out).not.toContain('abc123-secret-token')
    })
  })
})
