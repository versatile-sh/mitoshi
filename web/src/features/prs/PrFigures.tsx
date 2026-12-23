import { count, relativeShort } from '../../lib/format'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'
import { nameOf } from '../../lib/repo'
import { Stat, StatGrid, type StatTone } from '../../ui'
import { oldestOf } from './list'
import { needOf, needText, type Need } from './needs'
import type { PrSummary } from './types'

type Tile = { need: Need; tone: StatTone; info: string; none: string; drill: string }

const tiles: Tile[] = [
  {
    need: 'fix',
    tone: 'danger',
    info: 'A check failed on the latest commit, a reviewer asked for changes, or the branch conflicts with its base. Drafts are left out.',
    none: 'Nothing needs a fix',
    drill: 'List the ones that need a fix',
  },
  {
    need: 'checks',
    tone: 'neutral',
    info: 'Nothing failed so far, and at least one check of the latest commit still runs or waits for a runner.',
    none: 'No check is running',
    drill: 'List the ones whose checks run',
  },
  {
    need: 'review',
    tone: 'warn',
    info: 'The checks are done and GitHub still asks for an approval.',
    none: 'Nothing waits for a reviewer',
    drill: 'List the ones that need a review',
  },
  {
    need: 'merge',
    tone: 'ok',
    info: 'Every check passed, no approval is missing and nothing conflicts. Its page says whether GitHub asks for more, such as an update of the branch.',
    none: 'None has passed everything',
    drill: 'List the ones that wait for a merge',
  },
]

const reviewed: ReadonlySet<Need> = new Set(['review', 'merge'])

/** How many open pull requests wait for what, each figure a way to list them. `prs` is undefined while they load. */
export const PrFigures = ({ prs }: { prs: readonly PrSummary[] | undefined }) => {
  const now = useNow(RELATIVE_TICK_MS)
  const unread = (prs ?? []).some((p) => needOf(p) === null)
  return (
    <StatGrid>
      {tiles.map(({ need, tone, info, none, drill }) => {
        const found = (prs ?? []).filter((p) => needOf(p) === need)
        const oldest = oldestOf(found)
        const hidden = found.length === 0 && unread && reviewed.has(need)
        return (
          <Stat
            key={need}
            id={`prs-${need}`}
            title={needText[need]}
            info={info}
            {...(prs && !hidden ? { value: count(found.length) } : {})}
            tone={found.length > 0 ? tone : 'neutral'}
            {...(found.length > 0 ? { drill: { to: `/prs?needs=${need}`, label: drill } } : {})}
            sub={
              !prs
                ? undefined
                : hidden
                  ? 'GitHub did not send the reviews'
                  : oldest?.created_at
                    ? `Oldest: ${nameOf(oldest.repo)} #${oldest.number}, ${relativeShort(oldest.created_at, now)}`
                    : found.length > 0
                      ? undefined
                      : none
            }
          />
        )
      })}
    </StatGrid>
  )
}
