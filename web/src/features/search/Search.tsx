import { useCallback, useEffect, useMemo, useState, type KeyboardEvent } from 'react'
import { onPlace, place } from '../../app/address'
import { useConfig } from '../../app/config'
import { useAppDispatch, useAppSelector, useAppStore } from '../../app/hooks'
import { go } from '../../app/navigate'
import { setTimeRange } from '../../app/range'
import { useRefreshNow } from '../../app/refresh'
import { useOnlyRepo } from '../../app/pageFilters'
import { setHelp, setPalette, toggleSidebar, toggleTheme } from '../../app/uiSlice'
import { toggleFavourite } from '../../app/workspaceSlice'
import { sessionOf } from '../../shell/session'
import { useViewport } from '../../shell/useViewport'
import { Palette, sizedPanels, type PaletteItem } from '../../ui'
import { openAssistant } from '../assistant/panel'
import { asked, summonMenu } from '../context/asked'
import { useActs } from '../context/useActs'
import { useQuarantining } from '../flaky/Quarantining'
import { useRepoList } from '../fleet/api'
import { useSettingsQuery } from '../settings/api'
import { useActiveOrg, useFavouriteRepos, useOrgs, useSwitchOrg } from '../workspace/org'
import { appActs, panelActs, runActs, screenActs, type AppDoings } from './acts'
import { knownIn, type Known } from './known'
import { readPlaces } from './recent'
import { searchOf } from './search'
import { nearest, readMissing } from './sources'
import './search.css'

export { keepPlaces } from './recent'

const REPO = 'repo:'

/** What the app has read when the search opens, and once more when what nobody had read has come. */
const useKnown = (repos: readonly string[]): Known => {
  const store = useAppStore()
  const [known, setKnown] = useState(() => knownIn(store.getState().api.queries))
  const [wanted] = useState(repos)
  const [first] = useState(known)
  useEffect(
    function readTheRest() {
      let gone = false
      void readMissing(store.dispatch, first, wanted).then((came) => {
        if (came && !gone) setKnown(knownIn(store.getState().api.queries))
      })
      return () => {
        gone = true
      }
    },
    [store, first, wanted],
  )
  return known
}

const useAppDoings = (org: string): AppDoings => {
  const dispatch = useAppDispatch()
  const { ai } = sessionOf(useConfig())
  const dark = useAppSelector((s) => s.ui.theme) === 'dark'
  const wide = useViewport() === 'wide'
  const orgs = useOrgs()
  const change = useSwitchOrg()
  const refresh = useRefreshNow()
  return useMemo(
    () => ({
      ask: ai ? openAssistant : null,
      sidebar: wide ? () => dispatch(toggleSidebar()) : null,
      theme: { dark, toggle: () => dispatch(toggleTheme()) },
      org: { open: org, all: orgs, change },
      refresh,
      help: () => dispatch(setHelp(true)),
      range: (preset) => setTimeRange({ kind: 'preset', preset }),
    }),
    [dispatch, ai, wide, dark, org, orgs, change, refresh],
  )
}

/** The search over every place, thing and action of the app, from the first letter on; what it lists is taken from what the app has read already. `typed` is what was typed while it was on its way. */
export const Search = ({ typed }: { typed: () => string }) => {
  const dispatch = useAppDispatch()
  const store = useAppStore()
  const { isAdmin, adminAi, mode } = sessionOf(useConfig())
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const onlyRepos = useAppSelector((s) => s.ui.paletteScope) === 'repos'
  const remembered = useAppSelector((s) => s.ui.repo)
  const [here] = useState(place)
  const [places] = useState(readPlaces)
  const [panels] = useState(sizedPanels)
  const repos = useRepoList()
  const favourites = useFavouriteRepos()
  const org = useActiveOrg()
  const only = useOnlyRepo()
  const known = useKnown(nearest(only ?? remembered, favourites, repos))
  const { data: settings } = useSettingsQuery()
  const quarantining = useQuarantining()
  const act = useActs()
  const doings = useAppDoings(org)
  const narrow = useViewport() === 'narrow'

  const find = useMemo(() => {
    const starred = new Set(favourites)
    const reach = {
      queries: store.getState().api.queries,
      known,
      here,
      only,
      org,
      isFavourite: (name: string) => starred.has(name),
      quarantining,
      act,
    }
    return searchOf({
      known,
      repos,
      favourites,
      org,
      here,
      only,
      lastRepo: remembered,
      who: { isAdmin, adminAi, isLocal: mode === 'local' },
      settings,
      places,
      onlyRepos,
      screenActs: screenActs(reach),
      otherActs: [...panelActs(panels), ...runActs(reach), ...appActs(doings)],
    })
  }, [
    store,
    known,
    repos,
    favourites,
    org,
    here,
    only,
    remembered,
    isAdmin,
    adminAi,
    mode,
    settings,
    places,
    panels,
    onlyRepos,
    quarantining,
    act,
    doings,
  ])

  const close = useCallback(() => dispatch(setPalette(false)), [dispatch])
  useEffect(
    function makeWay() {
      const stops = [asked.subscribe(close), onPlace(close)]
      return () => stops.forEach((stop) => stop())
    },
    [close],
  )

  const onItemKey = (e: KeyboardEvent<HTMLElement>, marked: PaletteItem | undefined): void => {
    if (!e.altKey || e.code !== 'KeyS' || !marked?.id.startsWith(REPO)) return
    e.preventDefault()
    dispatch(toggleFavourite(marked.id.slice(REPO.length)))
  }

  return (
    <Palette
      open={open}
      onClose={close}
      label="Command palette"
      placeholder={
        onlyRepos ? 'Find a repository' : narrow ? 'Find anything' : 'Find anything, or paste a GitHub link'
      }
      find={find}
      onGo={go}
      emptyText={(text) => `No repository is called “${text.trim()}”.`}
      typed={typed}
      onMenu={summonMenu}
      onItemKey={onItemKey}
    />
  )
}
