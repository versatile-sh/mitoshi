import { describe, expect, it } from 'vite-plus/test'
import { parseRoute } from './route'
import { titleOf } from './title'

const title = (hash: string, workflow?: string): string => titleOf(parseRoute(hash, ''), workflow)

describe('titleOf', () => {
  it('names a run page by its id and workflow', () => {
    expect(title('#/run/o/r/42/1', 'CI')).toBe('Run #42 · CI · Mitoshi')
  })
  it('falls back to the repository until the workflow is known', () => {
    expect(title('#/run/o/r/42/1')).toBe('Run #42 · o/r · Mitoshi')
  })
  it('names a repository tab by its page and repository', () => {
    expect(title('#/r/o/r/pipelines')).toBe('Pipelines · o/r · Mitoshi')
    expect(title('#/r/o/r')).toBe('Overview · o/r · Mitoshi')
  })
  it('names a pull request', () => {
    expect(title('#/pr/o/r/7')).toBe('Pull request #7 · o/r · Mitoshi')
  })
  it('names the portal pages and their tab', () => {
    expect(title('#/')).toBe('Home · Mitoshi')
    expect(title('#/repos')).toBe('Repositories · Mitoshi')
    expect(title('#/alerting/sinks')).toBe('Alerting · Sinks · Mitoshi')
    expect(title('#/settings')).toBe('Settings · Mitoshi')
    expect(title('#/settings/detectors')).toBe('Settings · Detectors · Mitoshi')
    expect(title('#/admin/audit')).toBe('Audit log · Mitoshi')
  })
})
