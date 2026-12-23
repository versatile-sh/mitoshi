import { emptyKnown, type Known, type KnownRun } from './known'
import type { Source } from './search'

export const run = (over: Partial<KnownRun> & { id: number }): KnownRun => ({
  provider: 'github',
  repo: 'acme/web',
  attempt: 1,
  workflow: 'ci',
  status: 'completed',
  conclusion: 'success',
  created_at: '2026-12-18T15:06:04Z',
  ...over,
})

export const known = (over: Partial<Known> = {}): Known => ({ ...emptyKnown(), ...over })

export const source = (over: Partial<Source> = {}): Source => ({
  known: known(),
  repos: ['acme/api', 'acme/web'],
  favourites: [],
  org: 'acme',
  here: '/runs',
  only: null,
  lastRepo: 'acme/web',
  who: { isAdmin: false, adminAi: false, isLocal: false },
  settings: null,
  places: [],
  onlyRepos: false,
  screenActs: [],
  otherActs: [],
  ...over,
})
