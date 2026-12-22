import { Tip } from '../../ui'
import type { Health, RepoCardData } from '../overview/types'

export const healthText: Record<Health, { label: string; tip: string }> = {
  ok: { label: 'Healthy', tip: 'The runs of the default branch are passing.' },
  warn: { label: 'Needs attention', tip: 'Green now, but the default branch failed lately.' },
  failing: { label: 'Failing', tip: 'The newest run of a workflow on the default branch failed.' },
  unknown: { label: 'Not enough data', tip: 'Not enough runs yet to judge.' },
}

const noRunsText = { pending: 'Reading', paused: 'Not read yet', refused: 'Not read' } as const

/** What stands in for the runs of a repository that has none to show: it is being read, will be, was refused by GitHub, or never ran a workflow. */
export const noRuns = (card: Pick<RepoCardData, 'unread'>): string =>
  card.unread ? noRunsText[card.unread] : 'No runs yet'

/** The dot that stands for the health of a repository, with its meaning in a tooltip. */
export const HealthDot = ({ health }: { health: Health }) => (
  <Tip tip={`${healthText[health].label}. ${healthText[health].tip}`}>
    <span
      className={`health-dot is-${health}`}
      role="img"
      aria-label={`Health: ${healthText[health].label}`}
    />
  </Tip>
)
