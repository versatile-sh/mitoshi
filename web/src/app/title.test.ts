import { describe, expect, it } from 'vite-plus/test'
import { parseRoute } from './route'
import { titleOf } from './title'

const title = (hash: string, workflow?: string): string => titleOf(parseRoute(hash, ''), workflow)

describe('titleOf', () => {
  it('names a run page by its id and workflow', () => {
    expect(title('#/run/o/r/42/1', 'CI')).toBe('Mitoshi · CI · Run #42')
  })
  it('falls back to the repository until the workflow is known', () => {
    expect(title('#/run/o/r/42/1')).toBe('Mitoshi · o/r · Run #42')
  })
  it('names a repository tab by its page and repository', () => {
    expect(title('#/r/o/r/pipelines')).toBe('Mitoshi · o/r · Pipelines')
    expect(title('#/r/o/r')).toBe('Mitoshi · o/r · Overview')
  })
  it('names a pull request', () => {
    expect(title('#/pr/o/r/7')).toBe('Mitoshi · o/r · Pull request #7')
  })
  it('names the portal pages and their tab', () => {
    expect(title('#/')).toBe('Mitoshi · Home')
    expect(title('#/repos')).toBe('Mitoshi · Repositories')
    expect(title('#/alerting/sinks')).toBe('Mitoshi · Alerting · Sinks')
    expect(title('#/settings')).toBe('Mitoshi · Settings')
    expect(title('#/settings/detectors')).toBe('Mitoshi · Settings · Detectors')
    expect(title('#/admin/audit')).toBe('Mitoshi · Audit log')
  })
})
