import { useMemo } from 'react'
import { useConfig } from '../../app/config'
import { useTimeRange } from '../../app/range'
import { useVariables } from '../../app/variables'
import { dateTime } from '../../lib/format'
import { pageTime } from '../../lib/now'
import type { RunSummary } from '../../model/types'
import { Icon, LinkButton } from '../../ui'
import { windowOf } from '../trends/derive'
import { exportsNotice, grafanaUrl, runsBeforeExport, sinksLabel } from './grafana'
import './exports.css'

export type ExportsBannerProps = { runs: RunSummary[]; repo?: string }

const earlier = (n: number): string =>
  n === 0
    ? 'No run in this range finished before that.'
    : `${n} ${n === 1 ? 'run' : 'runs'} in this range finished earlier and ${n === 1 ? 'is' : 'are'} not in them.`

/** A calm line saying when Grafana and OTLP started counting and how many runs of the range predate it; with a repository it links to Grafana with the same filters. */
export const ExportsBanner = ({ runs, repo }: ExportsBannerProps) => {
  const config = useConfig()
  const time = useTimeRange()
  const vars = useVariables()
  const notice = useMemo(() => exportsNotice(config), [config])
  if (!notice) return null
  const before = runsBeforeExport(runs, notice.since)
  const win = windowOf(time, pageTime())
  const href = repo
    ? grafanaUrl(notice.grafanaUrl, {
        repo,
        workflows: vars.workflow,
        refs: vars.ref,
        from: win.from,
        to: win.to,
      })
    : null
  return (
    <aside className="ex-note" aria-label="Export freshness">
      <Icon name="info" size={14} />
      <p className="ex-text">
        {sinksLabel(notice)} charts count runs that completed since{' '}
        <strong className="mono">{dateTime(notice.since)}</strong>
        {notice.observed === null
          ? ''
          : `, ${notice.observed} ${notice.observed === 1 ? 'run' : 'runs'} counted so far`}
        . {earlier(before)}
      </p>
      {href ? (
        <LinkButton href={href} icon="external" external>
          Open in Grafana
        </LinkButton>
      ) : null}
    </aside>
  )
}
