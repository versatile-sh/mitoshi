import { describe, expect, it } from 'vite-plus/test'
import { canErase, erasureCall, readErasure, sameTarget, targetReady, type ErasureTarget } from './erasure'

const preview = readErasure({
  scope: 'repo',
  target: 'acme/web',
  dry_run: true,
  tables: { samples: 40, runs: 3 },
  blobs: 2,
  total: 45,
  confirm: 'acme/web',
})

describe('readErasure', () => {
  it('reads the counts in a stable order and drops what is malformed', () => {
    expect(preview?.tables).toEqual([
      { table: 'runs', rows: 3 },
      { table: 'samples', rows: 40 },
    ])
    expect(preview?.dryRun).toBe(true)
    expect(preview?.blobs).toBe(2)
    expect(preview?.notes).toEqual([])
  })
  it.each([['text'], [null], [{ scope: 'all', dry_run: true }], [{ scope: 'repo' }]])(
    'is null for %j',
    (body) => {
      expect(readErasure(body)).toBeNull()
    },
  )
  it('counts a negative or fractional number as zero', () => {
    expect(
      readErasure({ scope: 'org', dry_run: false, tables: { runs: -1, samples: 1.5 }, blobs: -3 })?.tables,
    ).toEqual([
      { table: 'runs', rows: 0 },
      { table: 'samples', rows: 0 },
    ])
  })
})

describe('canErase', () => {
  it('needs a preview and the exact previewed name', () => {
    expect(canErase(null, 'acme/web')).toBe(false)
    expect(canErase(preview, '')).toBe(false)
    expect(canErase(preview, 'acme')).toBe(false)
    expect(canErase(preview, 'acme/web')).toBe(true)
    expect(canErase(preview, '  ACME/Web ')).toBe(true)
  })
  it('refuses a report that was already a real run', () => {
    const real = readErasure({
      scope: 'repo',
      target: 'acme/web',
      dry_run: false,
      tables: {},
      confirm: 'acme/web',
    })
    expect(canErase(real, 'acme/web')).toBe(false)
  })
  it('refuses a preview that carries no name to type', () => {
    const blank = readErasure({ scope: 'repo', dry_run: true, tables: {}, confirm: '' })
    expect(canErase(blank, '')).toBe(false)
  })
})

const target = (t: Partial<ErasureTarget>): ErasureTarget => ({
  scope: 'user',
  kind: 'login',
  value: ' octocat ',
  ...t,
})

describe('erasureCall', () => {
  it('sends a dry run without a confirmation', () => {
    expect(erasureCall({ target: target({}), dryRun: true, confirm: 'ignored' })).toEqual({
      path: 'admin/erasure/user',
      body: { login: 'octocat', dry_run: true },
    })
  })
  it('sends the typed confirmation with a real run', () => {
    expect(
      erasureCall({ target: target({ kind: 'sub', value: 'idp|1' }), dryRun: false, confirm: ' idp|1 ' }),
    ).toEqual({
      path: 'admin/erasure/user',
      body: { sub: 'idp|1', dry_run: false, confirm: 'idp|1' },
    })
    expect(
      erasureCall({
        target: target({ scope: 'repo', value: 'acme/web' }),
        dryRun: false,
        confirm: 'acme/web',
      }).body,
    ).toEqual({
      repo: 'acme/web',
      dry_run: false,
      confirm: 'acme/web',
    })
    expect(
      erasureCall({ target: target({ scope: 'org', value: 'acme' }), dryRun: true, confirm: '' }),
    ).toEqual({
      path: 'admin/erasure/org',
      body: { owner: 'acme', dry_run: true },
    })
  })
})

describe('targetReady and sameTarget', () => {
  it('needs owner/name for a repository and any text otherwise', () => {
    expect(targetReady({ scope: 'repo', kind: 'login', value: 'acme' })).toBe(false)
    expect(targetReady({ scope: 'repo', kind: 'login', value: 'acme/web' })).toBe(true)
    expect(targetReady({ scope: 'org', kind: 'login', value: '  ' })).toBe(false)
    expect(targetReady({ scope: 'user', kind: 'sub', value: 'idp|1' })).toBe(true)
  })
  it('treats a changed scope, kind or name as another target so an old preview cannot confirm it', () => {
    const a: ErasureTarget = { scope: 'repo', kind: 'login', value: 'acme/web' }
    expect(sameTarget(a, { ...a, value: ' ACME/web ' })).toBe(true)
    expect(sameTarget(a, { ...a, value: 'acme/api' })).toBe(false)
    expect(sameTarget(a, { ...a, scope: 'org' })).toBe(false)
    expect(sameTarget(a, { ...a, kind: 'sub' })).toBe(false)
  })
})
