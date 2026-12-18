import type { Mode } from '../../model/types'
import { describe, expect, it } from 'vite-plus/test'
import { loginTarget } from './redirect'

describe('loginTarget', () => {
  it.each<[string, unknown, Mode, string, string | null]>([
    ['a 401 in team mode', 401, 'server', '#/runs/o/r', '#/login'],
    ['a 401 already on the login page', 401, 'server', '#/login?error=no_access', null],
    ['a 401 in local mode', 401, 'local', '#/', null],
    ['a 401 in the demo', 401, 'demo', '#/', null],
    ['a 404 in team mode', 404, 'server', '#/', null],
    ['a network failure', 'FETCH_ERROR', 'server', '#/', null],
  ])('%s', (_name, status, mode, hash, want) => {
    expect(loginTarget(status, mode, hash)).toBe(want)
  })
})
