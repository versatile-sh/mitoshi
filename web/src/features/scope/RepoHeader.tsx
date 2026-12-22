import { setCompare, useCompare } from '../../app/compare'
import { useConfig } from '../../app/config'
import { href, repoTabs, type RepoTab } from '../../app/route'
import { plural } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { readsVariables, repoVariableKeys, VariablesBar } from '../../shell/VariablesBar'
import { Badge, Icon, LinkButton, RouteLink, StatusIcon, Switch, RelativeTime } from '../../ui'
import { useOverviewData } from '../overview/api'
import { HealthDot, healthText } from '../repos/RepoHealth'
import { isLocalRepo } from '../fleet/derive'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { repoValues } from '../extensions/read'
import { repoTabLabel } from './tabs'

const readers = repoTabs.filter(readsVariables).map((t) => repoTabLabel[t])

const FILTER_NOTE = `Filters apply to ${readers.slice(0, -1).join(', ')} and ${readers.at(-1)}`

/** Repository name, the variable chips (dimmed on the tabs that ignore them), the GitHub link and the facts of the open repository. */
export const RepoHeader = ({ repo, tab }: { repo: string; tab: RepoTab }) => {
  const config = useConfig()
  const now = useNow(RELATIVE_TICK_MS)
  const overview = useOverviewData()
  const card = overview?.repos.find((r) => r.repo === repo)
  const followed = card !== undefined || config.repos.includes(repo)
  const last = card?.last_run
  const applies = readsVariables(tab)
  const compare = useCompare()
  return (
    <header className="page-head scope-head">
      <h1 className="page-title scope-title" title={repo}>
        {nameOf(repo)}
      </h1>
      <div className="scope-tools">
        <div className="scope-filters" data-applies={applies} {...(applies ? {} : { title: FILTER_NOTE })}>
          <VariablesBar keys={repoVariableKeys} repo={repo} disabled={!applies} />
        </div>
        {tab === 'trends' && config.mode !== 'demo' ? (
          <Switch label="Compare to previous period" checked={compare} onChange={setCompare} />
        ) : null}
        <ExtensionLinks on="repository" values={repoValues(repo)} />
        {isLocalRepo(repo) ? null : (
          <LinkButton href={`https://github.com/${repo}`} icon="external" external>
            Open on GitHub
          </LinkButton>
        )}
      </div>
      <ul className="scope-facts" aria-label="Repository facts">
        <li>
          <HealthDot health={card?.health ?? 'unknown'} />
          <span>{healthText[card?.health ?? 'unknown'].label}</span>
        </li>
        {card ? (
          <li>
            <Icon name="branch" size={14} />
            <span className="mono">{card.default_branch}</span>
          </li>
        ) : null}
        {card ? (
          <li>
            <Icon name="pr" size={14} />
            {tab === 'prs' ? (
              <span>{plural(card.open_prs, 'open pull request')}</span>
            ) : (
              <RouteLink to={href({ name: 'repo', repo, tab: 'prs' })}>
                {plural(card.open_prs, 'open pull request')}
              </RouteLink>
            )}
          </li>
        ) : null}
        {last ? (
          <li>
            <StatusIcon status={last.status} conclusion={last.conclusion} size={14} />
            <RouteLink to={href({ name: 'run', repo, id: last.id, attempt: last.attempt })}>
              Last run <RelativeTime at={last.created_at} now={now} />
            </RouteLink>
          </li>
        ) : null}
        {followed ? null : (
          <li>
            <Badge tone="neutral">Not followed</Badge>
          </li>
        )}
        {config.sampler ? null : (
          <li>
            <Badge tone="neutral" title="The sampler step reports CPU, memory and disk of each job">
              Sampler off
            </Badge>
          </li>
        )}
      </ul>
    </header>
  )
}
