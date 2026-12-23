import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../app/store'
import type { Route } from '../app/route'
import { Sidebar } from './Sidebar'

const current = vi.hoisted(() => ({ route: { name: 'overview' } as Route }))

vi.mock('../app/route', async (original) => ({
  ...(await original<typeof import('../app/route')>()),
  useRouteFact: (factOf: (route: Route) => unknown) => factOf(current.route),
}))
vi.mock('../features/overview/api', () => ({ useOverview: () => ({ data: undefined }) }))
vi.mock('./SidebarNav', () => ({ SidebarNav: () => null }))
vi.mock('./SidebarFooter', () => ({ SidebarFooter: () => null }))

const at = (route: Route): string => {
  current.route = route
  return renderToStaticMarkup(
    <Provider store={createStore()}>
      <Sidebar expanded fold={null} onNavigate={() => {}} />
    </Provider>,
  )
}

describe('Sidebar brand', () => {
  it('links to Home from any other page', () => {
    expect(at({ name: 'repos' })).toMatch(/<a href="#\/" class="route-link brand" aria-label="Mitoshi, home"/)
  })

  it('is plain text on Home, because a link there would open the page already open', () => {
    const out = at({ name: 'overview' })
    expect(out).toContain('<span class="brand">')
    expect(out).not.toMatch(/<a [^>]*class="[^"]*brand/)
  })
})
