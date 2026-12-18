import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { go } from '../../app/navigate'
import { href, repoOf, useRoute } from '../../app/route'
import { setRepo } from '../../app/uiSlice'
import { setOrg } from '../../app/workspaceSlice'
import {
  LOCAL_ORG,
  categoriesOf,
  firstRepoOf,
  lensRepos,
  orgsOf,
  resolveOrg,
  sameOrg,
  settleLens,
  type Category,
  type Lens,
} from '../../lib/workspace'
import { useFleetReposQuery } from './api'

/** Every repository the signed-in person can see, across organizations. */
export const useAllRepos = (): string[] => {
  const config = useConfig()
  const { data } = useFleetReposQuery()
  return useMemo(() => [...new Set([...config.repos, ...(data ?? [])])].toSorted(), [config.repos, data])
}

export const useOrgs = (): string[] => {
  const repos = useAllRepos()
  return useMemo(() => orgsOf(repos), [repos])
}

/** The organization the portal is working in: the open repository's, the Local page's, or the one chosen last. */
export const useActiveOrg = (): string => {
  const remembered = useAppSelector((s) => s.ui.repo)
  const saved = useAppSelector((s) => s.workspace.prefs.org)
  const route = useRoute(remembered)
  const orgs = useOrgs()
  if (route.name === 'local' && orgs.some((o) => o.toLowerCase() === LOCAL_ORG)) return LOCAL_ORG
  return resolveOrg(orgs, repoOf(route) ?? '', saved)
}

export const useLens = (): Lens => {
  const lens = useAppSelector((s) => s.workspace.lens)
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const org = useActiveOrg()
  return useMemo(() => settleLens(lens, prefs, org), [lens, prefs, org])
}

export const useCategories = (): Category[] => {
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const org = useActiveOrg()
  return useMemo(() => categoriesOf(prefs, org), [prefs, org])
}

/** The repositories of the active organization the active lens lets through, favourites first. */
export const useLensRepos = (): string[] => {
  const all = useAllRepos()
  const prefs = useAppSelector((s) => s.workspace.prefs)
  const org = useActiveOrg()
  const lens = useLens()
  return useMemo(() => lensRepos(all, lens, prefs, org), [all, lens, prefs, org])
}

/** Switches organization, and leaves a page that belongs to the one being left. */
export const useSwitchOrg = (): ((org: string) => void) => {
  const dispatch = useAppDispatch()
  const all = useAllRepos()
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = useRoute(remembered)
  return (org) => {
    dispatch(setOrg(org))
    dispatch(setRepo(firstRepoOf(all, org)))
    if (sameOrg(org, LOCAL_ORG)) go(href({ name: 'local' }))
    else if (repoOf(route) !== null || route.name === 'local') go(href({ name: 'overview' }))
  }
}
