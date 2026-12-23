import { describe, expect, it } from 'vite-plus/test'
import {
  codeAhead,
  codeOf,
  Dashboard,
  PrPipeline,
  repoParts,
  RunSurface,
  RunTests,
  settingsParts,
  WorkflowFileView,
} from './pages'
import { parseRoute, repoTabs, settingsSections } from './route'

const sources = import.meta.glob<string>('../features/**/*.tsx', {
  query: '?raw',
  import: 'default',
  eager: true,
})

const code = (hash: string) => codeOf(parseRoute(hash))

describe('the code of a route', () => {
  it('has the tab it opens beside its page', () => {
    for (const tab of repoTabs)
      if (tab !== 'overview') expect(code(`#/r/acme/web/${tab}`), tab).toContain(repoParts[tab])
    for (const tab of settingsSections) expect(code(`#/settings/${tab}`), tab).toContain(settingsParts[tab])
    expect(code('#/run/acme/web/7/1?tab=tests')).toContain(RunTests)
    expect(code('#/pr/acme/web/7?tab=pipeline')).toContain(PrPipeline)
    expect(code('#/?tab=dashboard')).toContain(Dashboard)
    expect(code('#/r/acme/web/workflows?wf=ci.yml&view=file')).toContain(WorkflowFileView)
  })

  it('is one piece for a page that opens on its first tab', () => {
    for (const hash of [
      '#/run/acme/web/7/1',
      '#/pr/acme/web/7',
      '#/r/acme/web/overview',
      '#/settings/general',
    ])
      expect(code(hash), hash).toHaveLength(1)
  })
})

describe('the code brought ahead', () => {
  it('starts with the page on screen and its other tabs', () => {
    const run = codeAhead(parseRoute('#/run/acme/web/7/1'))
    expect(run.slice(0, 3)).toEqual([...code('#/run/acme/web/7/1'), RunTests, RunSurface])
    const repo = codeAhead(parseRoute('#/r/acme/web/logs'))
    expect(repo[1]).toBe(repoParts.logs)
    expect(repo.slice(2, 9)).toEqual(Object.values(repoParts))
  })

  it('has every tab of every page, whatever page is on screen', () => {
    const all = codeAhead(parseRoute('#/'))
    for (const p of [
      ...Object.values(repoParts),
      ...Object.values(settingsParts),
      RunTests,
      RunSurface,
      PrPipeline,
    ])
      expect(all).toContain(p)
  })
})

describe('a tab of a page', () => {
  it('loads its code through the list of app/pages, which brings it before the click; only a layer of the shell loads by itself', () => {
    const own = Object.entries(sources)
      .filter(([file, source]) => !file.includes('.test.') && /\blazy\(/.test(source))
      .map(([file]) => file)
    expect(own.filter((file) => !file.endsWith('Layer.tsx'))).toEqual([])
  })
})
