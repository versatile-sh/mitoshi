import { useEffect, useMemo, useState } from 'react'
import { api, poll, useSyncQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useAppDispatch } from '../../app/hooks'
import { useRouteFact, type Route } from '../../app/route'
import { useOverviewProgress } from '../overview/api'
import { useFleetReposQuery } from '../workspace/api'
import { useActiveOrg } from '../workspace/org'
import { useFleetProgress } from './api'
import { isLocalRepo } from './derive'
import {
  answersOf,
  firstReadOf,
  neverRan,
  NOT_ASKED,
  pageRead,
  refusalsOf,
  toldNext,
  toldNothing,
  type FirstRead,
  type Refusal,
  type Told,
} from './firstRead'

const QUICK_MS = 500
const CROWD = 20
const CROWD_MS = 2000
const JOBS_MS = 3000
const HALTED_MS = 30_000

const paceOf = (read: FirstRead | null, busy: boolean): number => {
  if (read?.state === 'paused') return HALTED_MS
  if (read?.state === 'listing' || read?.state === 'reading') return read.total > CROWD ? CROWD_MS : QUICK_MS
  return busy ? JOBS_MS : 0
}

const isHome = (route: Route): boolean => route.name === 'overview'

/** `read` is the first reading under way, or refused; `pages` is what a page may say of it, which stays on the reading until the answers on screen include its last repository, and blank until they include one; `refusals` are the repositories GitHub did not let Mitoshi read, and `idle` all of them when no workflow ever ran in one. */
type Reading = {
  read: FirstRead | null
  pages: FirstRead | null
  refusals: Refusal[]
  idle: string[] | null
}

/** Follows the first reading of the repositories in view, of `scope` alone inside a repository: it asks the server again while the reading runs, first of the runs and then of their jobs, and has every page ask again each time a repository moved on. Home draws its figures from the lists of runs, so these are asked for before it takes the place of the reading. Only the shell mounts it. */
export const useFirstRead = (scope: string | null): Reading => {
  const config = useConfig()
  const dispatch = useAppDispatch()
  const org = useActiveOrg()
  const demo = config.mode === 'demo'
  const unread = config.unread === true
  const [listing, setListing] = useState(config.listing === true)
  const [every, setEvery] = useState(unread ? QUICK_MS : 0)
  const [told, setTold] = useState<Told | null>(unread ? toldNothing(org) : null)
  const fleet = useFleetReposQuery(undefined, listing ? poll(QUICK_MS) : {})
  const sync = useSyncQuery({ org }, { skip: demo, ...(every > 0 ? poll(every) : {}) })
  const overview = useOverviewProgress()
  const home = useRouteFact(isHome)
  const lists = useFleetProgress(home && told?.blank === true)
  const waits = home && told !== null && (told.blank || told.shown === 0)
  const page = answersOf([overview, ...lists, ...(lists.length === 0 && waits ? [NOT_ASKED] : [])])
  const rows = useMemo(() => sync.currentData?.filter((r) => !isLocalRepo(r.repo)), [sync.currentData])
  const inView = useMemo(
    () => (scope === null ? rows : rows?.filter((r) => r.repo.toLowerCase() === scope.toLowerCase())),
    [rows, scope],
  )
  const idle = useMemo(() => neverRan(inView), [inView])
  const facts = { listing, unread, known: config.repos.length }
  const read = firstReadOf({ syncs: inView, ...facts })

  const stillListing = fleet.data?.listing ?? listing
  if (stillListing !== listing) setListing(stillListing)
  const pace = demo
    ? 0
    : paceOf(firstReadOf({ syncs: rows, ...facts }), rows?.some((r) => r.syncing) ?? false)
  if (pace !== every) setEvery(pace)
  const next = rows === undefined ? told : toldNext(told, org, rows, page)
  if (next !== told) setTold(next)

  useEffect(
    function askPagesAgain() {
      if (told?.again) dispatch(api.util.invalidateTags(['Live']))
    },
    [told, dispatch],
  )
  if (demo) return { read: null, pages: null, refusals: [], idle: null }
  return { read, pages: pageRead(read, told, inView ?? [], page), refusals: refusalsOf(inView), idle }
}
