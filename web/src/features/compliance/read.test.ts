import { describe, expect, it } from 'vite-plus/test'
import { licenseSummary, readCompliance, shortCommit } from './read'

const doc = {
  version: '1.2.3',
  commit: 'abcdef0123456789',
  dirty: false,
  go_version: 'go1.26',
  provenance: { status: 'declared', ref: 'https://example.test/a', note: 'n' },
  sbom: {
    embedded: true,
    format: 'CycloneDX',
    components: 5,
    unlicensed: 1,
    licenses: [
      { license: 'MIT', count: 3 },
      { license: 'Apache-2.0', count: 1 },
    ],
  },
  dependencies: {
    licenses_allowed: ['MIT'],
    copyleft: 'refused',
    preference: 'standard library first',
    modules: 2,
    direct: [{ path: 'github.com/jackc/pgx/v5', version: 'v5.13.0' }],
  },
  links: [
    { label: 'Verify a release', url: 'https://github.com/x/y/blob/main/docs/VERIFY.md' },
    { label: 'Bad', url: 'javascript:alert(1)' },
  ],
}

describe('readCompliance', () => {
  it('reads every section and keeps only https links', () => {
    const c = readCompliance(doc)
    expect(c?.version).toBe('1.2.3')
    expect(c?.provenance.status).toBe('declared')
    expect(c?.sbom).toMatchObject({ embedded: true, components: 5 })
    expect(c?.dependencies.direct).toHaveLength(1)
    expect(c?.links.map((l) => l.label)).toEqual(['Verify a release'])
  })

  it('treats a dev build as not embedded and not declared', () => {
    const c = readCompliance({
      version: 'dev',
      sbom: { embedded: false, note: 'not embedded in dev builds' },
    })
    expect(c?.sbom.embedded).toBe(false)
    expect(c?.sbom.note).toBe('not embedded in dev builds')
    expect(c?.provenance.status).toBe('not_declared')
  })

  it('refuses other bodies', () => {
    expect(readCompliance({ nope: 1 })).toBeNull()
    expect(readCompliance(null)).toBeNull()
  })
})

describe('summaries', () => {
  it('shortens a commit id', () => {
    expect(shortCommit('abcdef0123456789')).toBe('abcdef012345')
    expect(shortCommit('')).toBe('–')
  })

  it('lists the leading licences and the unlicensed count', () => {
    const c = readCompliance(doc)
    expect(c && licenseSummary(c.sbom)).toBe('MIT 3, Apache-2.0 1, 1 without a licence')
  })
})
