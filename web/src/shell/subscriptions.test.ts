import { describe, expect, it } from 'vite-plus/test'
import app from '../app/App.tsx?raw'
import repoHeader from '../features/scope/RepoHeader.tsx?raw'
import shell from './Shell.tsx?raw'

describe('what the frame subscribes to', () => {
  it('leaves the fetch state to the bar that shows it', () => {
    expect(shell).not.toContain('useAnyFetching')
    expect(shell).toContain('<ShellTop>')
  })

  it('does not follow the remembered repository, which only stands in for a legacy link', () => {
    expect(app).not.toMatch(/s\.ui\.repo/)
    expect(shell).not.toMatch(/s\.ui\.repo/)
  })

  it('reads only the data of the overview in the repository header', () => {
    expect(repoHeader).toContain('useOverviewData')
    expect(repoHeader).not.toMatch(/useOverview\(/)
  })
})
