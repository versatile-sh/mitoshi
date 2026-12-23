import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import type { ReactNode } from 'react'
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

const strip = (value: View, all = sections, tools?: ReactNode): string =>
  renderToStaticMarkup(
    <SectionTabs
      label="Run sections"
      base="run"
      value={value}
      sections={all}
      onChange={() => {}}
      tools={tools}
    />,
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

  it('writes a count with its thousands apart', () => {
    const views = [
      { value: 'jobs' as const, label: 'List', count: 1204 },
      { value: 'graph' as const, label: 'Timeline' },
    ]
    const html = strip('jobs', [{ value: 'jobs', label: 'Jobs', count: 2160, views }])
    expect(html).toContain('>2,160</span>')
    expect(html).toContain('List 1,204')
  })

  it('has no switch for a section with one view', () => {
    expect(strip('summary')).not.toContain('radiogroup')
    expect(
      strip('jobs', [{ value: 'jobs', label: 'Jobs', views: [{ value: 'jobs', label: 'List' }] }]),
    ).not.toContain('radiogroup')
  })

  it('holds the filters of the open tab at the end of the strip, before the switch of its views', () => {
    const html = strip('jobs', sections, <button type="button">Branch</button>)
    expect(html).toMatch(/section-tools.*Branch.*radiogroup/)
    expect(strip('summary')).toContain(
      '<div class="section-tools"><span class="section-tabs-end"></span></div>',
    )
  })
})

const FEATURES = join(import.meta.dirname, '../features')
const SHARES_ITS_ROW = new Set([
  'e2e/E2EPage.tsx',
  'flaky/FlakyPage.tsx',
  'livetests/ProfilePage.tsx',
  'tuning/TuningPage.tsx',
])

/** The props a file gives to `Page`, without what stands inside braces. */
const pageProps = (source: string): string[] =>
  source
    .split(/<Page(?=\s)/)
    .slice(1)
    .map((rest) => {
      let depth = 0
      let props = ''
      for (const c of rest) {
        if (c === '}') depth -= 1
        if (depth === 0 && c === '>') break
        if (depth === 0) props += c
        if (c === '{') depth += 1
      }
      return props
    })

describe('the actions of a page with tabs', () => {
  it('stand at the end of its tabs, never on a line of their own', () => {
    const alone = readdirSync(FEATURES, { recursive: true, encoding: 'utf8' })
      .filter((file) => file.endsWith('.tsx') && !file.endsWith('.test.tsx') && !SHARES_ITS_ROW.has(file))
      .filter((file) => {
        const source = readFileSync(join(FEATURES, file), 'utf8')
        return (
          /<(?:Section)?Tabs\b/.test(source) &&
          pageProps(source).some((props) => /\bactions=/.test(props) && !/\bviews=/.test(props))
        )
      })
    expect(alone).toEqual([])
  })

  it('keep their place beside the tabs on a phone when they are short, after the views of the open tab', () => {
    const html = renderToStaticMarkup(
      <SectionTabs
        label="Sections"
        base="pr"
        value="jobs"
        sections={sections}
        onChange={() => {}}
        tools={<button type="button">Merge</button>}
        short
      />,
    )
    expect(html).toContain('class="section-tabs is-short"')
    expect(html).toMatch(/section-tools.*radiogroup.*Merge/)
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
