import { Fragment, useEffect, useRef } from 'react'
import { useRunQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useCurrentRoute } from '../app/hooks'
import { runName } from '../lib/runName'
import { Icon, RouteLink, useFlip } from '../ui'
import { crumbsOf, pageTitle, type Crumb } from './crumbs'
import { sessionOf, workspaceName } from './session'

const Segment = ({ crumb, current }: { crumb: Crumb; current: boolean }) => {
  const full = `${crumb.owner ?? ''}${crumb.label}`
  const inner = (
    <>
      <Icon name={crumb.icon} size={14} />
      <span className="crumb-text">
        {crumb.owner ? <span className="crumb-owner">{crumb.owner}</span> : null}
        {crumb.label}
      </span>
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

export const Breadcrumbs = () => {
  const config = useConfig()
  const route = useCurrentRoute()
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { currentData } = useRunQuery(key ?? { repo: '', id: 0, attempt: 0 }, { skip: key === null })
  const jobId = route.name === 'run' ? route.job : undefined
  const jobName = jobId === undefined ? undefined : currentData?.jobs?.find((j) => j.id === jobId)?.name
  const crumbs = crumbsOf(route, {
    workspace: workspaceName(sessionOf(config).mode),
    jobName,
    runName: currentData ? runName(currentData.run) : undefined,
  })
  const title = pageTitle(crumbs)
  const list = useRef<HTMLOListElement>(null)
  useFlip(
    list,
    crumbs.map((c) => c.key),
  )
  useEffect(() => {
    document.title = title
  }, [title])
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      <span className="visually-hidden" role="status" aria-live="polite">
        {title}
      </span>
      <ol className="crumb-list" ref={list}>
        {crumbs.map((c, i) => (
          <Fragment key={c.key}>
            {i > 0 ? (
              <li className="crumb-sep" aria-hidden>
                <Icon name="chevron-right" size={14} />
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
