import { useCallback, useRef, useState, type ReactNode } from 'react'
import type { LiveState } from '../api/live'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { href, parseRoute, useHash } from '../app/route'
import { setRepo, toggleTheme } from '../app/uiSlice'
import { useOverviewQuery } from '../features/overview/api'
import { Button } from '../ui'
import { Logo } from './Logo'
import { RepoSwitcher } from './RepoSwitcher'
import { ShortcutsSheet } from './ShortcutsSheet'
import { useShortcuts, type ShortcutAction } from './shortcuts'
import './shell.css'

const liveText: Record<LiveState, string> = {
  connecting: 'connecting',
  live: 'live',
  retrying: 'reconnecting',
  static: 'snapshot',
}

export const LivePill = ({ state, mode }: { state: LiveState; mode: string }) => (
  <span className={`live-pill is-${state}`} role="status" aria-live="polite">
    <span className="live-dot" aria-hidden />
    {mode === 'demo' ? 'demo data' : liveText[state]}
  </span>
)

type Section = 'overview' | 'runs' | 'prs'

const sectionOf = (name: string): Section =>
  name === 'overview' ? 'overview' : name === 'prs' || name === 'pr' ? 'prs' : 'runs'

const sectionHref = (s: Section, repo: string): string =>
  s === 'overview' ? href({ name: 'overview' }) : href({ name: s, repo })

const items: { section: Section; label: string }[] = [
  { section: 'overview', label: 'Overview' },
  { section: 'runs', label: 'Runs' },
  { section: 'prs', label: 'Pull requests' },
]

export type HeaderProps = { crumbs?: ReactNode; live?: ReactNode }

export const Header = ({ crumbs, live }: HeaderProps) => {
  const dispatch = useAppDispatch()
  const theme = useAppSelector((s) => s.ui.theme)
  const remembered = useAppSelector((s) => s.ui.repo)
  const route = parseRoute(useHash(), remembered)
  const repo = route.name === 'overview' ? remembered : route.repo
  const section = sectionOf(route.name)
  const { data } = useOverviewQuery()
  const repos = [...new Set([...(data?.repos.map((r) => r.repo) ?? []), ...(repo ? [repo] : [])])]
  const searchRef = useRef<HTMLInputElement>(null)
  const [help, setHelp] = useState(false)

  const go = useCallback((s: Section, r: string) => {
    location.hash = sectionHref(s, r)
  }, [])
  const onAction = useCallback(
    (a: ShortcutAction) => {
      if (a === 'search') searchRef.current?.focus()
      else if (a === 'help') setHelp(true)
      else go(a, repo)
    },
    [go, repo],
  )
  useShortcuts(onAction)

  return (
    <>
      <header className="app-header">
        <a className="brand" href="#/" aria-label="versatile-actions, overview">
          <Logo />
          <span className="brand-name">versatile-actions</span>
        </a>
        <nav className="main-nav" aria-label="Primary">
          {items.map((i) => (
            <a
              key={i.section}
              className={i.section === section ? 'nav-link is-active' : 'nav-link'}
              href={sectionHref(i.section, repo)}
              aria-current={i.section === section ? 'page' : undefined}
            >
              {i.label}
            </a>
          ))}
        </nav>
        {crumbs ? (
          <nav className="crumbs" aria-label="Breadcrumb">
            {crumbs}
          </nav>
        ) : null}
        <div className="header-tools">
          <RepoSwitcher
            repo={repo}
            repos={repos}
            inputRef={searchRef}
            onSelect={(r) => {
              dispatch(setRepo(r))
              go(section === 'overview' ? 'runs' : section, r)
            }}
          />
          {live}
          <Button
            variant="ghost"
            icon="keyboard"
            aria-label="Keyboard shortcuts"
            onClick={() => setHelp(true)}
          />
          <Button
            variant="ghost"
            icon={theme === 'dark' ? 'sun' : 'moon'}
            aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
            onClick={() => dispatch(toggleTheme())}
          />
        </div>
      </header>
      <ShortcutsSheet open={help} onClose={() => setHelp(false)} />
    </>
  )
}
