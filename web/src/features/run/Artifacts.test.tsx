import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it } from 'vite-plus/test'
import { ArtifactList } from './Artifacts'
import type { RunArtifacts } from './runExtrasApi'

const now = Date.parse('2026-12-20T12:00:00Z')
const link = 'https://github.com/o/r/actions/runs/1#artifacts'

const data: RunArtifacts = {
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
  const html = renderToStaticMarkup(<ArtifactList data={data} link={link} now={now} />)

  it('shows name, size, relative created and expires time', () => {
    expect(html).toContain('dist')
    expect(html).toContain('2 h ago')
    expect(html).toContain('in 30 d')
  })

  it('links a live artifact to the provider run page and never to its bytes', () => {
    expect(html).toContain(`href="${link}"`)
    expect(html).not.toContain('/zip')
    expect(html.match(/Download<\/a>|>Download</g)?.length).toBeGreaterThan(0)
  })

  it('marks an expired artifact and offers no download for it', () => {
    expect(html).toContain('expired')
    expect(html.split('<tr').filter((r) => r.includes('>old<') && r.includes('href='))).toHaveLength(0)
  })

  it('warns when the list is cut', () => {
    const cut = renderToStaticMarkup(<ArtifactList data={{ ...data, truncated: true }} link={link} now={now} />)
    expect(cut).toContain('more artifacts than this list shows')
  })
})
