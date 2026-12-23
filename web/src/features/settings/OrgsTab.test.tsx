import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import { createStore } from '../../app/store'
import { OrgScopePromptView } from '../overview/OrgScopePrompt'
import { OrgsBody } from './OrgsTab'
import { readOrgsDoc, type OrgsDoc } from './orgsModel'

const doc = (over: Record<string, unknown> = {}): OrgsDoc => {
  const read = readOrgsDoc({
    owners: [
      { login: 'acme', repos: 12 },
      { login: 'ana', repos: 1 },
    ],
    selected: [],
    chosen: false,
    version: 0,
    persisted: true,
    pinned: false,
    ...over,
  })
  if (!read) throw new Error('fixture')
  return read
}

const saver = { saving: false, saved: false, error: undefined, save: () => {}, reload: () => {} }

const html = (d: OrgsDoc): string =>
  renderToStaticMarkup(
    <Provider store={createStore()}>
      <ConfigProvider value={{ mode: 'local', repos: [] }}>
        <OrgsBody doc={d} saver={saver} />
      </ConfigProvider>
    </Provider>,
  )

describe('OrgsBody', () => {
  it('lists every owner as a labelled checkbox row with its repository count', () => {
    const out = html(doc())
    expect(out).toContain('acme')
    expect(out).toContain('12 repositories')
    expect(out).toContain('1 repository')
    expect(out.match(/<label class="st-row st-org"/g)).toHaveLength(2)
    expect(out).toContain('Every organization that the token of the server sees')
  })

  it('ticks the chosen owners only', () => {
    const out = html(doc({ selected: ['acme'], chosen: true, version: 1 }))
    expect(out.match(/type="checkbox"[^>]*checked=""/g)).toHaveLength(1)
    expect(out).toContain('The others are hidden')
  })

  it('is read-only with the reason, and has nothing to save, when the server fixes the scope', () => {
    const out = html(
      doc({ pinned: true, pinned_reason: 'the --org flag of this server', selected: ['acme'] }),
    )
    expect(out).toContain('Fixed by the --org flag of this server')
    expect(out).toContain('disabled=""')
    expect(out).not.toContain('Save')
  })

  it('says a count is a minimum when the list was cut short', () => {
    const out = html(doc({ partial: true }))
    expect(out).toContain('12+ repositories')
    expect(out).toContain('counts are a minimum')
  })

  it('warns when the choice is not persisted', () => {
    expect(html(doc({ persisted: false }))).toContain('lost when the server restarts')
  })
})

describe('OrgScopePromptView', () => {
  it('links to the Organizations tab and can be dismissed', () => {
    const out = renderToStaticMarkup(<OrgScopePromptView count={3} onDismiss={() => {}} />)
    expect(out).toContain('Your token sees 3 organizations.')
    expect(out).toContain('href="/settings/orgs"')
    expect(out).toContain('aria-label="Dismiss"')
  })
})

describe('the one-time prompt', () => {
  it('is dismissed for good once dismissed', async () => {
    const store = new Map<string, string>()
    const stub = {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    }
    const real = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
    Object.defineProperty(globalThis, 'localStorage', { value: stub, configurable: true })
    try {
      const { dismissPrompt, promptDismissed } = await import('../overview/OrgScopePrompt')
      expect(promptDismissed()).toBe(false)
      dismissPrompt()
      expect(promptDismissed()).toBe(true)
    } finally {
      if (real) Object.defineProperty(globalThis, 'localStorage', real)
      else Reflect.deleteProperty(globalThis, 'localStorage')
    }
  })
})
