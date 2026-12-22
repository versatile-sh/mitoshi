import { describe, expect, it } from 'vite-plus/test'
import { runTabs } from '../../app/route'
import { navGroups, navPage, navPages } from '../../shell/nav'
import { repoTabLabel } from '../scope/tabs'
import { runTabLabel } from './tabs'

const listsRuns = [navPage('runs')?.label, repoTabLabel.runs, 'Pipeline', 'Pipelines', 'Workflow runs']

describe('the tab names of a run page', () => {
  it('name every tab', () => {
    expect(Object.keys(runTabLabel).toSorted()).toEqual(runTabs.toSorted())
  })

  it('never reuse the name of a page that lists runs', () => {
    const names = Object.values(runTabLabel).map((n) => n.toLowerCase())
    for (const listed of listsRuns) expect(names).not.toContain(listed?.toLowerCase())
  })

  it('never say pipeline, a word the sidebar and the repository tabs do not use for a run either', () => {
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
