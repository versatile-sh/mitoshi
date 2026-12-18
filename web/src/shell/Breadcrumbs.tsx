import { Fragment } from 'react'
import { useRunQuery } from '../api/api'
import { useConfig } from '../app/config'
import { useAppSelector } from '../app/hooks'
import { parseRoute, useHash } from '../app/route'
import { Icon } from '../ui'
import { crumbsOf, type Crumb } from './crumbs'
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
    <a className="crumb" href={crumb.href} title={full}>
      {inner}
    </a>
  )
}

export const Breadcrumbs = () => {
  const config = useConfig()
  const remembered = useAppSelector((s) => s.ui.repo)
  const selected = useAppSelector((s) => s.ui.selectedJob)
  const route = parseRoute(useHash(), remembered)
  const key = route.name === 'run' ? { repo: route.repo, id: route.id, attempt: route.attempt } : null
  const { data } = useRunQuery(key ?? { repo: '', id: 0, attempt: 0 }, { skip: key === null })
  const jobId = route.name === 'run' ? (route.job ?? selected) : null
  const jobName = jobId === null ? undefined : data?.jobs?.find((j) => j.id === jobId)?.name
  const crumbs = crumbsOf(route, { workspace: workspaceName(sessionOf(config).mode), jobName })
  return (
    <nav className="crumbs" aria-label="Breadcrumb">
      <ol className="crumb-list">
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
