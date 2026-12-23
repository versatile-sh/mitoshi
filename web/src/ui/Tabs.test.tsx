import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { Tabs, type TabItem } from './Tabs'

type View = 'overview' | 'boards'

const tabs: TabItem<View>[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'boards', label: 'Release week', list: { label: 'Dashboards', children: () => 'all of them' } },
]

const strip = (value: View): string =>
  renderToStaticMarkup(<Tabs label="Sections" base="home" value={value} tabs={tabs} onChange={() => {}} />)

describe('a tab with a list behind it', () => {
  it('says that it opens something once it is the open tab', () => {
    const html = strip('boards')
    expect(html.match(/aria-haspopup="dialog"/g)).toHaveLength(1)
    expect(html).toMatch(
      /aria-selected="true"[^>]*aria-controls="home-panel-boards"[^>]*aria-expanded="false"/,
    )
    expect(html).toContain('class="tab-more"')
  })

  it('is a tab like the others until then', () => {
    const html = strip('overview')
    expect(html).not.toContain('aria-haspopup')
    expect(html).not.toContain('tab-more')
  })

  it('draws the list only when it is opened', () => {
    expect(strip('boards')).not.toContain('all of them')
  })
})
