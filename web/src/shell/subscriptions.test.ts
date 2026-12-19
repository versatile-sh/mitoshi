import { describe, expect, it } from 'vite-plus/test'
import app from '../app/App.tsx?raw'
import repoHeader from '../features/scope/RepoHeader.tsx?raw'
import shell from './Shell.tsx?raw'
import refreshControl from './RefreshControl.tsx?raw'
import refresh from '../app/refresh.ts?raw'
import shellTop from './ShellTop.tsx?raw'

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

  it('shows refresh as busy only for a click, never for background polling', () => {
    expect(refresh).not.toContain('useAnyFetching')
    expect(refreshControl).toContain('useRefreshBusy')
    expect(shellTop).toContain('useRefreshBusy')
  })
})
