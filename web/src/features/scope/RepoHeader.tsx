import { useConfig } from '../../app/config'
import { href } from '../../app/route'
import { relative } from '../../lib/format'
import { useNow } from '../../lib/now'
import { Badge, Icon, LinkButton, StatusIcon } from '../../ui'
import { useOverview } from '../overview/api'
import { HealthDot, healthText } from '../overview/RepoCard'
import { isLocalRepo } from '../fleet/derive'

const split = (repo: string): { owner: string; name: string } => {
  const at = repo.indexOf('/')
  return at === -1 ? { owner: '', name: repo } : { owner: repo.slice(0, at + 1), name: repo.slice(at + 1) }
}

/** Name, health, default branch, open pull requests, last run and follow state of the open repository. */
export const RepoHeader = ({ repo }: { repo: string }) => {
  const config = useConfig()
  const now = useNow()
  const { data } = useOverview()
  const card = data?.repos.find((r) => r.repo === repo)
  const followed = card !== undefined || config.repos.includes(repo)
  const last = card?.last_run
  const { owner, name } = split(repo)
  return (
    <header className="page-head scope-head">
      <div className="page-titles">
        <h1 className="page-title scope-title" title={repo}>
          {owner ? <span className="dt-owner">{owner}</span> : null}
          {name}
        </h1>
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
              <a href={href({ name: 'repo', repo, tab: 'prs' })}>
                {card.open_prs} open {card.open_prs === 1 ? 'pull request' : 'pull requests'}
              </a>
            </li>
          ) : null}
          {last ? (
            <li>
              <StatusIcon status={last.status} conclusion={last.conclusion} size={14} />
              <a href={href({ name: 'run', repo, id: last.id, attempt: last.attempt })}>
                Last run {relative(last.created_at, now)}
              </a>
            </li>
          ) : null}
          <li>
            <Badge tone={followed ? 'ok' : 'neutral'}>{followed ? 'Followed' : 'Not followed'}</Badge>
          </li>
          <li>
            <Badge
              tone={config.sampler ? 'accent' : 'neutral'}
              title="The sampler step reports CPU, memory and disk of each job"
            >
              {config.sampler ? 'Sampler on' : 'Sampler off'}
            </Badge>
          </li>
        </ul>
      </div>
      {isLocalRepo(repo) ? null : (
        <div className="page-actions">
          <LinkButton href={`https://github.com/${repo}`} icon="external" external>
            Open on GitHub
          </LinkButton>
        </div>
      )}
    </header>
  )
}
