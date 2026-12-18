import type { ReactNode } from 'react'
import type { LiveState } from '../api/live'
import { useAppDispatch, useAppSelector } from '../app/hooks'
import { toggleTheme } from '../app/uiSlice'
import { Button } from '../ui'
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

export const Header = ({ crumbs, live }: { crumbs: ReactNode; live: ReactNode }) => {
  const dispatch = useAppDispatch()
  const theme = useAppSelector((s) => s.ui.theme)
  return (
    <header className="app-header">
      <a className="brand" href="#/" aria-label="versatile-actions, runs">
        <svg width="20" height="20" viewBox="0 0 16 16" aria-hidden>
          <rect width="16" height="16" rx="3.5" className="brand-plate" />
          <path d="M4 4h3v8H4zM9 7h3v5H9z" className="brand-bars" />
        </svg>
        <span className="brand-name">versatile-actions</span>
      </a>
      <nav className="crumbs" aria-label="Breadcrumb">
        {crumbs}
      </nav>
      <div className="header-tools">
        {live}
        <Button
          variant="ghost"
          icon={theme === 'dark' ? 'sun' : 'moon'}
          aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
          onClick={() => dispatch(toggleTheme())}
        />
      </div>
    </header>
  )
}
