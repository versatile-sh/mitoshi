import { useCallback, useMemo } from 'react'
import { place } from '../../app/address'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { go } from '../../app/navigate'
import { href, repoOf, routeOf, useRouteFact } from '../../app/route'
import { setRepo } from '../../app/uiSlice'
import { setOrg } from '../../app/workspaceSlice'
import { LOCAL_ORG, favouritesOf, firstRepoOf, orgsOf, resolveOrg, sameOrg } from '../../lib/workspace'
import { useFleetReposQuery } from './api'

/** Every repository the signed-in person can see, across organizations. */
export const useAllRepos = (): string[] => {
  const config = useConfig()
  const { data } = useFleetReposQuery(undefined, { selectFromResult: (result) => ({ data: result.data }) })
  return useMemo(
    () => [...new Set([...config.repos, ...(data?.repos ?? [])])].toSorted(),
    [config.repos, data],
  )
}

export const useOrgs = (): string[] => {
  const repos = useAllRepos()
  return useMemo(() => orgsOf(repos), [repos])
}

/** The organization the portal is working in: the open repository's, the Local page's, or the one chosen last. */
export const useActiveOrg = (): string => {
  const saved = useAppSelector((s) => s.workspace.prefs.org)
  const local = useRouteFact((r) => r.name === 'local')
  const repo = useRouteFact(repoOf)
  const orgs = useOrgs()
  if (local && orgs.some((o) => o.toLowerCase() === LOCAL_ORG)) return LOCAL_ORG
  return resolveOrg(orgs, repo ?? '', saved)
}

/** The favourites of the active organization, in the order the server lists its repositories. */
export const useFavouriteRepos = (): string[] => {
  const all = useAllRepos()
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const org = useActiveOrg()
  return useMemo(() => favouritesOf(all, prefs, org), [all, prefs, org])
}

/** Switches organization, and leaves a page that belongs to the one being left. */
export const useSwitchOrg = (): ((org: string) => void) => {
  const dispatch = useAppDispatch()
  const all = useAllRepos()
  return useCallback(
    (org: string) => {
      const route = routeOf(place())
      dispatch(setOrg(org))
      dispatch(setRepo(firstRepoOf(all, org)))
      if (sameOrg(org, LOCAL_ORG)) go(href({ name: 'local' }))
      else if (repoOf(route) !== null || route.name === 'local') go(href({ name: 'overview' }))
    },
    [dispatch, all],
  )
}
