import { renderToStaticMarkup } from 'react-dom/server'
import { Provider } from 'react-redux'
import { describe, expect, it, vi } from 'vite-plus/test'
import { createStore } from '../../app/store'
import { ArtifactList, RunArtifacts as Panel } from './Artifacts'
import { downloadUrl, runExtrasApi, type RunArtifacts } from './runExtrasApi'

vi.stubGlobal('location', { pathname: '/', search: '' })

const now = Date.parse('2026-12-20T12:00:00Z')
const data: RunArtifacts = {
  url: 'https://github.com/o/r/actions/runs/1#artifacts',
  truncated: false,
  artifacts: [
    {
      id: 1,
      name: 'dist',
      size_bytes: 2048,
      expired: false,
      created_at: '2026-12-20T10:00:00Z',
      expires_at: '2027-01-19T10:00:00Z',
    },
    { id: 2, name: 'old', size_bytes: 10, expired: true },
  ],
}

describe('ArtifactList', () => {
  const html = renderToStaticMarkup(<ArtifactList data={data} now={now} />)

  it('shows name, size, relative created and expires time', () => {
    expect(html).toContain('dist')
    expect(html).toContain('2 h ago')
    expect(html).toContain('in 30 d')
  })

  it('downloads each artifact from its own page at GitHub, and never from the interface for programs', () => {
    expect(html).toContain('href="https://github.com/o/r/actions/runs/1/artifacts/1"')
    expect(html).toContain('aria-label="Download dist from GitHub"')
    expect(html).not.toMatch(/\/zip|api\.github/)
  })

  it('marks an expired artifact and offers no download for it', () => {
    expect(html).toContain('>Expired<')
    expect(html.split('<tr').filter((r) => r.includes('>old<') && r.includes('href='))).toHaveLength(0)
  })

  it('warns when the list is cut', () => {
    const cut = renderToStaticMarkup(<ArtifactList data={{ ...data, truncated: true }} now={now} />)
    expect(cut).toContain('more artifacts than this list shows')
  })
})

const run = { repo: 'o/r', id: 1, attempt: 1 }

const panel = async (listing: RunArtifacts) => {
  const store = createStore()
  await store.dispatch(runExtrasApi.util.upsertQueryData('runArtifacts', run, listing))
  return renderToStaticMarkup(
    <Provider store={store}>
      <Panel run={run} />
    </Provider>,
  )
}

describe('RunArtifacts', () => {
  it('counts what it lists', async () => {
    expect(await panel(data)).toContain('2 artifacts')
  })

  it('says once that a run kept nothing', async () => {
    const html = await panel({ ...data, artifacts: [] })
    expect(html).toContain('No artifacts')
    expect(html).not.toContain('0 artifacts')
  })
})

describe('downloadUrl', () => {
  it('is missing without a list, and for an address that is no web page', () => {
    expect(downloadUrl(undefined, 1)).toBeUndefined()
    expect(downloadUrl('javascript:alert(1)#artifacts', 1)).toBeUndefined()
  })
})
