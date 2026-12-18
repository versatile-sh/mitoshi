import { href, type Route } from '../../app/route'
import { duration, relative, shortSha } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Header, LivePill } from '../../shell/Header'
import { Badge, Cell, Empty, ErrorState, Icon, LinkButton, Skeleton, StatusIcon } from '../../ui'
import { RunsTable } from '../runs/RunsTable'
import { usePrQuery } from './api'
import { groupChecks, rollupText, type CheckGroup } from './derive'
import { PrRollup, PrStateBadge } from './PrBits'
import type { Check, PrDetail } from './types'
import './prs.css'

type PrRoute = Extract<Route, { name: 'pr' }>

const CheckRow = ({ check, repo, group }: { check: Check; repo: string; group: CheckGroup }) => {
  const runHref =
    check.run_id !== undefined
      ? href({ name: 'run', repo, id: check.run_id, attempt: group.run?.attempt ?? 0 })
      : null
  return (
    <li className="check-row">
      <StatusIcon status={check.status} conclusion={check.conclusion} />
      <span className="check-name">
        {runHref ? (
          <a href={runHref}>{check.name}</a>
        ) : check.url ? (
          <a href={check.url} target="_blank" rel="noreferrer noopener">
            {check.name}
          </a>
        ) : (
          check.name
        )}
        {check.required ? <Badge tone="info">required</Badge> : null}
        {check.annotations_count > 0 ? (
          <Badge tone="warn" title="Annotations reported by this check">
            {check.annotations_count} notes
          </Badge>
        ) : null}
      </span>
      <span className="mono muted check-duration">
        {check.duration_s > 0 ? duration(check.duration_s) : '–'}
      </span>
      {check.url ? (
        <LinkButton href={check.url} icon="external" external label={`Open ${check.name} on the provider`} />
      ) : (
        <span />
      )}
    </li>
  )
}

const Checks = ({ detail }: { detail: PrDetail }) => {
  const groups = groupChecks(detail.checks, detail.runs)
  if (groups.length === 0)
    return (
      <Empty title="No checks on this commit yet">
        Checks show up as soon as a workflow or an external service reports on the latest commit.
      </Empty>
    )
  return (
    <div className="check-groups">
      {groups.map((g) => (
        <section key={g.key} className="check-group" aria-label={g.label}>
          <h3 className="check-group-title">
            <span>{g.label}</span>
            {g.run ? (
              <a
                className="mono muted"
                href={href({ name: 'run', repo: detail.pr.repo, id: g.run.id, attempt: g.run.attempt })}
              >
                run #{g.run.id}
              </a>
            ) : null}
            {g.failing > 0 ? <Badge tone="danger">{g.failing} failed</Badge> : null}
          </h3>
          <ul className="check-list">
            {g.checks.map((c) => (
              <CheckRow key={c.id} check={c} repo={detail.pr.repo} group={g} />
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

export const PrPage = ({ route, mode }: { route: PrRoute; mode: string }) => {
  const now = useNow()
  const { data, isLoading, isError, error, refetch } = usePrQuery({ repo: route.repo, number: route.number })
  const crumbs = (
    <>
      <a href={href({ name: 'prs', repo: route.repo })}>{route.repo}</a>
      <span className="sep">/</span>
      <span aria-current="page" className="mono">
        #{route.number}
      </span>
    </>
  )
  const header = <Header crumbs={crumbs} live={<LivePill state="static" mode={mode} />} />

  if (isLoading || !data)
    return (
      <>
        {header}
        <main className="page">
          <Cell title="Pull request">
            {isError ? <ErrorState error={error} onRetry={() => void refetch()} /> : <Skeleton lines={6} />}
          </Cell>
        </main>
      </>
    )

  const { pr } = data
  return (
    <>
      {header}
      <main className="page">
        <Cell
          id="pr"
          span="wide"
          title={pr.title}
          meta={`#${pr.number}`}
          actions={
            <LinkButton
              href={pr.url}
              icon="external"
              external
              label="Open the pull request on the provider"
            />
          }
        >
          <div className="pr-head">
            <span className="pr-meta">
              <PrStateBadge pr={pr} />
              <span>{pr.author}</span>
              <span className="chip">
                <Icon name="branch" size={12} />
                {pr.branch}
                <Icon name="arrow-right" size={12} />
                {pr.base}
              </span>
              <span className="chip">
                <Icon name="commit" size={12} />
                {shortSha(pr.head_sha)}
              </span>
              <span className="muted">updated {relative(pr.updated_at, now)}</span>
            </span>
            <PrRollup checks={pr.checks} />
          </div>
        </Cell>
        <Cell
          id="checks"
          span="wide"
          title="Checks"
          meta={pr.checks.total ? `${rollupText(pr.checks)} passed` : undefined}
        >
          <Checks detail={data} />
        </Cell>
        <Cell id="pr-runs" span="wide" title="Workflow runs" meta={`${data.runs.length} on this commit`}>
          {data.runs.length === 0 ? (
            <Empty title="No workflow runs for this commit">
              Runs appear here once a workflow starts for the latest commit.
            </Empty>
          ) : (
            <RunsTable runs={data.runs} />
          )}
        </Cell>
      </main>
    </>
  )
}
