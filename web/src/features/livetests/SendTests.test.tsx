import { renderToStaticMarkup } from 'react-dom/server'
import { describe, expect, it, vi } from 'vite-plus/test'
import { ConfigProvider } from '../../app/config'
import type { Mode } from '../../model/types'
import { NoTimes } from './SendTests'

vi.stubGlobal('location', { pathname: '/tests/speed', search: '', origin: 'https://mitoshi.acme.test' })

const draw = (mode: Mode, repo = ''): string =>
  renderToStaticMarkup(
    <ConfigProvider value={{ mode, repos: ['acme/shop'] }}>
      <NoTimes repo={repo} />
    </ConfigProvider>,
  )

describe('the speed of tests that nobody has sent yet', () => {
  it('has the two steps for a server, with its own address in the one to copy', () => {
    const out = draw('server')
    expect(out).toContain('go test -json ./... | tee test.json')
    expect(out).toContain('endpoint: https://mitoshi.acme.test')
    expect(out).toContain('progress-file: test.json')
    expect(out).toContain('id-token: write')
    expect(out.match(/<li>/g)).toHaveLength(2)
  })

  it('shows an address of nobody with sample data', () => {
    expect(draw('demo')).toContain('endpoint: https://mitoshi.example.com')
  })

  it('says why the computer of the reader has none, and leads to the times it has', () => {
    const out = draw('local', 'acme/shop')
    expect(out).toContain('which the machines of GitHub cannot reach')
    expect(out).toContain('href="/tests?tab=slowest&amp;var-repo=acme/shop"')
    expect(out).not.toContain('progress-file')
  })

  it('uses no word that the page does not explain', () => {
    for (const mode of ['server', 'local', 'demo'] as const) expect(draw(mode)).not.toMatch(/sampler/i)
  })
})
