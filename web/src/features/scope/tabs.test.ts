import { describe, expect, it } from 'vite-plus/test'
import { sectionsOf } from './tabs'

const labels = (repo: string): string[] => sectionsOf(repo).map((s) => s.label)

describe('the tabs of a repository', () => {
  it('count the open pull requests on their own tab', () => {
    expect(sectionsOf('acme/web', 4).find((s) => s.value === 'prs')?.count).toBe(4)
    expect(sectionsOf('acme/web').find((s) => s.value === 'prs')?.count).toBeUndefined()
  })

  it('leave out the pull requests of a repository of this machine', () => {
    expect(labels('acme/web')).toContain('Pull requests')
    expect(labels('local/web')).not.toContain('Pull requests')
  })

  it('keep the workflows as a view of the runs', () => {
    const runs = sectionsOf('acme/web').find((s) => s.value === 'runs')
    expect(runs?.views?.map((v) => v.value)).toEqual(['runs', 'workflows'])
    expect(labels('acme/web')).not.toContain('Workflows')
  })
})
