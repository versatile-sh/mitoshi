import { describe, expect, it } from 'vite-plus/test'
import { runTabs } from '../../app/route'
import { navGroups, navPage, navPages } from '../../shell/nav'
import { repoTabLabel } from '../scope/tabs'
import { pipelineLabel, runTabLabel } from './tabs'

const listsRuns = [navPage('runs')?.label, repoTabLabel.runs, 'Pipeline', 'Pipelines', 'Workflow runs']

describe('the tab names of a run page', () => {
  it('name every tab', () => {
    expect(Object.keys(runTabLabel).toSorted()).toEqual(runTabs.toSorted())
  })

  it('never reuse the name of a page that lists runs', () => {
    const names = Object.values(runTabLabel).map((n) => n.toLowerCase())
    for (const listed of listsRuns) expect(names).not.toContain(listed?.toLowerCase())
  })

  it('say pipeline once, for the tab that shows the jobs in order, and nowhere else in the app', () => {
    expect(pipelineLabel).toBe('Pipeline')
    for (const name of Object.values(runTabLabel)) expect(name).not.toMatch(/pipeline/i)
    for (const item of [...navPages, ...navGroups.flatMap((g) => g.items)])
      expect(item.label).not.toMatch(/pipeline/i)
    for (const name of Object.values(repoTabLabel)) expect(name).not.toMatch(/pipeline/i)
  })

  it('are all different from each other', () => {
    const names = Object.values(runTabLabel)
    expect(new Set(names).size).toBe(names.length)
  })
})
