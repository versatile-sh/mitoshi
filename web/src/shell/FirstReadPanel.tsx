import { useState } from 'react'
import { useConfig } from '../app/config'
import { href } from '../app/route'
import { useRefreshBusy, useRefreshNow } from '../app/refresh'
import {
  firstReadPanel,
  firstReadText,
  refusalLines,
  wayOut,
  type FirstRead,
  type Refusal,
  type WayOut,
} from '../features/fleet/firstRead'
import { GuideLink } from '../features/help/GuideLink'
import { openHelp } from '../features/help/helpStore'
import { useGithubStatusQuery } from '../features/onboarding/api'
import { tokenList } from '../features/onboarding/read'
import { Banner, Button, Cell, Empty, LinkButton, Meter, RouteLink } from '../ui'

const useWayOut = (refusals: readonly Refusal[]): WayOut => {
  const mine = useConfig().mode === 'local' && refusals.some((r) => r.problem === 'no_permission')
  const { data } = useGithubStatusQuery(undefined, { skip: !mine })
  return wayOut(refusals, mine ? tokenList(data?.tokenPage ?? '') : '')
}

const showGuide = ({ guide, anchor }: { guide: string; anchor: string }) =>
  openHelp({ view: 'guide', guide, anchor })

const TryAgain = () => {
  const refresh = useRefreshNow()
  const busy = useRefreshBusy()
  return (
    <Button icon="refresh" className={busy ? 'is-spinning' : ''} aria-disabled={busy} onClick={refresh}>
      Try again
    </Button>
  )
}

const WayOutButton = ({ way }: { way: WayOut }) => {
  switch (way.kind) {
    case 'github':
      return (
        <LinkButton href={way.to} external>
          {way.label}
        </LinkButton>
      )
    case 'guide':
      return <Button onClick={() => showGuide(way)}>{way.label}</Button>
    default:
      return <LinkButton href={href({ name: 'settings', tab: way.tab })}>{way.label}</LinkButton>
  }
}

const WayOutLink = ({ way }: { way: WayOut }) => {
  switch (way.kind) {
    case 'github':
      return (
        <a href={way.to} target="_blank" rel="noreferrer noopener">
          {way.label}
        </a>
      )
    case 'guide':
      return (
        <GuideLink slug={way.guide} at={way.anchor} className="">
          {way.label}
        </GuideLink>
      )
    default:
      return <RouteLink to={href({ name: 'settings', tab: way.tab })}>{way.label}</RouteLink>
  }
}

const Refused = ({ refusals }: { refusals: readonly Refusal[] }) => {
  const way = useWayOut(refusals)
  return (
    <div className="first-read-actions">
      <TryAgain />
      <WayOutButton way={way} />
    </div>
  )
}

/** Stands in for a page while none of its data was read yet: what Mitoshi is doing, or why GitHub gave nothing and what to do about it. */
export const FirstReadPanel = ({ read }: { read: FirstRead }) => {
  const { title, why } = firstReadText(read)
  return (
    <div className="page-body fill-grid">
      <Cell id="first-read" size="fill" title={firstReadPanel(read)}>
        <div className="first-read" role="status">
          <Empty title={title}>{why}</Empty>
          {read.state === 'refused' && <Refused refusals={read.refusals} />}
          {(read.state === 'listing' || read.state === 'reading') && (
            <Meter
              value={read.total === 0 ? 0 : (100 * read.done) / read.total}
              label={title}
              indeterminate={read.done === 0}
            />
          )}
        </div>
      </Cell>
    </div>
  )
}

const Notice = ({ refusals, onDismiss }: { refusals: readonly Refusal[]; onDismiss: () => void }) => {
  const way = useWayOut(refusals)
  return (
    <Banner tone="warn" onDismiss={onDismiss}>
      {refusalLines(refusals).join(' ')} <WayOutLink way={way} />
    </Banner>
  )
}

/** The notice, above pages that do have data, that GitHub refused some of the followed repositories. */
export const RefusalNotice = ({ refusals }: { refusals: readonly Refusal[] }) => {
  const [dismissed, setDismissed] = useState('')
  const key = refusals.map((r) => `${r.repo}:${r.problem}`).join()
  if (refusals.length === 0 || dismissed === key) return null
  return <Notice refusals={refusals} onDismiss={() => setDismissed(key)} />
}
