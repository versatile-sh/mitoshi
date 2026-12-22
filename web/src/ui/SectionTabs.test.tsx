import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { AtTabsEnd, SectionTabs, sectionOf, type TabSection } from './SectionTabs'

type View = 'summary' | 'jobs' | 'graph' | 'shards'

const sections: TabSection<View>[] = [
  { value: 'summary', label: 'Summary' },
  {
    value: 'jobs',
    label: 'Jobs',
    count: 28,
    views: [
      { value: 'jobs', label: 'List' },
      { value: 'graph', label: 'Timeline' },
      { value: 'shards', label: 'Shards', count: 2 },
    ],
  },
]

const strip = (value: View, all = sections): string =>
  renderToStaticMarkup(
    <SectionTabs label="Run sections" base="run" value={value} sections={all} onChange={() => {}} />,
  )

describe('SectionTabs', () => {
  it('names the sections once and offers the views of the open one', () => {
    const html = strip('graph')
    expect(html.match(/role="tab"/g)).toHaveLength(2)
    expect(html).toMatch(/aria-selected="true"[^>]*aria-controls="run-panel-jobs"/)
    expect(html).toContain('role="radiogroup" aria-label="Jobs: view"')
    expect(html).toContain('Shards 2')
    expect(html).toMatch(/checked=""[^>]*value="graph"|value="graph"[^>]*checked=""/)
  })

  it('has no switch for a section with one view', () => {
    expect(strip('summary')).not.toContain('radiogroup')
    expect(
      strip('jobs', [{ value: 'jobs', label: 'Jobs', views: [{ value: 'jobs', label: 'List' }] }]),
    ).not.toContain('radiogroup')
  })
})

describe('sectionOf', () => {
  it('finds the tab that holds a view', () => {
    expect(sectionOf(sections, 'shards')).toBe('jobs')
    expect(sectionOf(sections, 'summary')).toBe('summary')
  })
})

describe('AtTabsEnd', () => {
  it('leaves a control where it is while no strip has a place for it', () => {
    expect(renderToStaticMarkup(<AtTabsEnd base="run">Source</AtTabsEnd>)).toBe('Source')
  })
})
