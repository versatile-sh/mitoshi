import { useConfig } from '../../app/config'
import { runLink } from '../../app/runLink'
import { repoWeb } from '../../lib/githubWeb'
import { useMedia } from '../../lib/media'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import {
  Badge,
  Chip,
  HeadBar,
  HeadState,
  LinkButton,
  RelativeTime,
  RouteLink,
  StatusIcon,
  type HeadTone,
} from '../../ui'
import { ExtensionLinks } from '../extensions/ExtensionLinks'
import { repoValues } from '../extensions/read'
import { isLocalRepo } from '../fleet/derive'
import { useOverviewData } from '../overview/api'
import type { Health } from '../overview/types'
import { judgedOn, reasonText } from '../repos/fleetRepos'
import { healthText } from '../repos/RepoHealth'

const toneOf: Record<Health, HeadTone> = { ok: 'ok', warn: 'warn', failing: 'danger', unknown: 'neutral' }

/** What the open repository is about, beside its name: its state and why, its default branch, its last run and the way to GitHub. */
export const RepoHeader = ({ repo }: { repo: string }) => {
  const config = useConfig()
  const now = useNow(RELATIVE_TICK_MS)
  const card = useOverviewData()?.repos.find((r) => r.repo === repo)
  const followed = card !== undefined || config.repos.includes(repo)
  const health = card?.health ?? 'unknown'
  const last = card?.last_run
  const roomy = useMedia('(min-width: 48.01rem)')
  return (
    <HeadBar
      short
      title={nameOf(repo)}
      facts={
        <>
          <HeadState
            tone={toneOf[health]}
            tip={card ? `${reasonText(card, now)}. ${judgedOn(card)}` : healthText[health].tip}
          >
            {healthText[health].label}
          </HeadState>
          {card && roomy ? <Chip icon="branch">{card.default_branch}</Chip> : null}
          {last ? (
            <span className="head-fact">
              <StatusIcon status={last.status} conclusion={last.conclusion} size={14} />
              <RouteLink className="goes" to={runLink(last)}>
                Last run <RelativeTime at={last.created_at} now={now} />
              </RouteLink>
            </span>
          ) : null}
          {followed ? null : <Badge tone="neutral">Not followed</Badge>}
          {config.sampler ? null : (
            <Badge tone="neutral" title="The sampler step reports CPU, memory and disk of each job">
              Sampler off
            </Badge>
          )}
        </>
      }
      actions={
        <>
          <ExtensionLinks on="repository" values={repoValues(repo)} />
          {isLocalRepo(repo) ? null : (
            <LinkButton
              href={repoWeb({ repo, url: last?.url })}
              icon="external"
              label="Open on GitHub"
              external
            >
              {roomy ? 'Open on GitHub' : 'GitHub'}
            </LinkButton>
          )}
        </>
      }
    />
  )
}
