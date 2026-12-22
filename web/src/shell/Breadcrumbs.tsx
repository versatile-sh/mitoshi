import { Fragment, useRef } from 'react'
import { useRunQuery } from '../api/api'
import { useCurrentRoute } from '../app/hooks'
import { usePrQuery } from '../features/prs/api'
import { runName } from '../lib/runName'
import { Icon, RouteLink, StatusIcon, useFlip } from '../ui'
import { crumbsOf, pageName, type Crumb } from './crumbs'

const Segment = ({ crumb, current }: { crumb: Crumb; current: boolean }) => {
  const full = `${crumb.owner ?? ''}${crumb.label}`
  const inner = (
    <>
      {crumb.state ? <StatusIcon {...crumb.state} /> : current ? null : <Icon name={crumb.icon} size={14} />}
      <span className="crumb-text">{crumb.label}</span>
      {crumb.short ? <span className="crumb-short">{crumb.short}</span> : null}
    </>
  )
  return current || !crumb.href ? (
    <span className="crumb" title={full} aria-current={current ? 'page' : undefined}>
      {inner}
    </span>
  ) : (
    <RouteLink className="crumb" to={crumb.href} title={full}>
      {inner}
    </RouteLink>
  )
}

/** Where the page is, in the top bar: what it belongs to first, then its own name, which is the only title on screen. */
export const Breadcrumbs = () => {
  const route = useCurrentRoute()
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { currentData } = useRunQuery(key ?? { repo: '', id: 0, attempt: 0 }, { skip: key === null })
  const run = currentData?.run
  const pull = route.name === 'pr' ? { repo: route.repo, number: route.number } : null
  const { currentData: opened } = usePrQuery(pull ?? { repo: '', number: 0 }, { skip: pull === null })
  const crumbs = crumbsOf(route, {
    runName: run ? runName(run) : undefined,
    runState: run,
    prTitle: opened?.pr.title,
  })
  const list = useRef<HTMLOListElement>(null)
  useFlip(
    list,
    crumbs.map((c) => c.key),
  )
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      <span className="visually-hidden" role="status" aria-live="polite">
        {pageName(crumbs)}
      </span>
      <ol className="crumb-list" ref={list}>
        {crumbs.map((c, i) => (
          <Fragment key={c.key}>
            {i > 0 ? (
              <li className="crumb-sep" aria-hidden>
                <Icon name="chevron-right" size={12} />
              </li>
            ) : null}
            <li className="crumb-item">
              <Segment crumb={c} current={i === crumbs.length - 1} />
            </li>
          </Fragment>
        ))}
      </ol>
    </nav>
  )
}
