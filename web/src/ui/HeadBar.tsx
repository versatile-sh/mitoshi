import type { ReactNode } from 'react'
import { useMedia } from '../lib/media'
import type { Tone } from './Badge'
import { Meter } from './Meter'
import { InTopBar } from './Page'
import { Tip } from './Tip'

export type HeadTone = Tone | 'queued'

export type HeadStateProps = { tone: HeadTone; tip?: string; children: ReactNode }

/** The state of what a page is about, in the colour of that state; `tip` says what the word stands for. */
export const HeadState = ({ tone, tip, children }: HeadStateProps) => {
  const state = <span className={`head-state tone-${tone}`}>{children}</span>
  return tip ? (
    <Tip tip={tip} placement="below" align="start">
      {state}
    </Tip>
  ) : (
    state
  )
}

export type HeadBarProps = {
  title: string
  facts: ReactNode
  actions?: ReactNode
  short?: boolean
  progress?: { value: number; label: string }
}

const ROOM = '(min-width: 100rem)'
const ROOM_FOR_SHORT = '(min-width: 64rem)'

/** What the page is about and what can be done with it: beside its name in the top bar while there is room, else in a row under it.
 * A `short` name, such as the one of a repository, leaves that room on a laptop and is whole in the path line of a phone. */
export const HeadBar = ({ title, facts, actions, short = false, progress }: HeadBarProps) => {
  const room = useMedia(short ? ROOM_FOR_SHORT : ROOM)
  const bar = (
    <div className="head-bar">
      <div className="head-facts">{facts}</div>
      {actions ? <div className="head-actions">{actions}</div> : null}
    </div>
  )
  return (
    <section className={room ? 'head' : 'head is-row'} aria-label={title}>
      <h1 className={short ? 'head-name is-short' : 'head-name'}>{title}</h1>
      {room ? <InTopBar>{bar}</InTopBar> : bar}
      {progress ? (
        <div className="head-progress">
          <Meter value={progress.value} label={progress.label} tone="accent" />
        </div>
      ) : null}
    </section>
  )
}

/** The head, the tabs and the filters of a page, which stay in place while what is under them scrolls. */
export const PageBars = ({ children }: { children: ReactNode }) => <div className="page-bars">{children}</div>
