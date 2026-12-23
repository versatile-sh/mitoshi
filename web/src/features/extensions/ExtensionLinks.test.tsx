import type { ReactNode } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { settingsApi } from '../settings/api'
import { LinksOut, useExtensionItems, type ExtensionLinksProps } from './ExtensionLinks'
import { ExtensionPartsProvider } from './parts'
import type { ExtensionLink } from './types'

const link = (title: string, over: Partial<ExtensionLink> = {}): ExtensionLink => ({
  id: title,
  extension: 'tools',
  title,
  on: ['repository'],
  url: 'https://tools.example.com/{repo}',
  ...over,
})

const here: ExtensionLinksProps = { on: 'repository', values: { repo: 'acme/web' } }

const withLinks = async (links: ExtensionLink[], body: ReactNode): Promise<string> => {
  const store = createStore()
  await store.dispatch(settingsApi.util.upsertQueryData('rawConfig', undefined, { extensions: { links } }))
  return renderToStaticMarkup(
    <Provider store={store}>
      <ExtensionPartsProvider>{body}</ExtensionPartsProvider>
    </Provider>,
  )
}

const ways = (links: ExtensionLink[], href: string | null = 'https://github.com/acme/web'): Promise<string> =>
  withLinks(
    links,
    <LinksOut {...here} href={href} label="Open on GitHub">
      Open on GitHub
    </LinksOut>,
  )

const Items = () => useExtensionItems(here)?.(() => {})

const MENU = 'aria-label="Open in another tool"'

describe('LinksOut', () => {
  it('is one link to GitHub on a server without extensions', async () => {
    const html = await ways([])
    expect(html).toMatch(/^<a class="btn btn-ghost" href="https:\/\/github\.com\/acme\/web"/)
    expect(html).not.toContain(MENU)
  })

  it('takes the same room in a head for one link of an extension as for five', async () => {
    const one = await ways([link('Service logs')])
    const five = ['Service logs', 'Deployments', 'Costs', 'Traces', 'On call'].map((title) => link(title))
    expect(one).toContain('href="https://github.com/acme/web"')
    expect(one).toContain(MENU)
    expect(await ways(five)).toBe(one)
    const items = await withLinks(five, <Items />)
    expect(items.match(/role="menuitem"/g)).toHaveLength(5)
    expect(items).toMatch(/href="https:\/\/tools\.example\.com\/acme%2Fweb"[^>]*>.*?Deployments/)
  })

  it('is the menu alone, with the sign of a way out, where GitHub has nothing', async () => {
    const html = await ways([link('Service logs')], null)
    expect(html).toMatch(/aria-label="Open in another tool"[^>]*><svg/)
    expect(html).not.toContain('github.com')
  })

  it('has no menu when no link has a value for every place', async () => {
    const links = [link('Traces', { url: 'https://tools.example.com/{sha}' }), link('Costs', { on: ['run'] })]
    expect(await ways(links)).not.toContain(MENU)
    expect(await ways(links, null)).toBe('')
  })
})
