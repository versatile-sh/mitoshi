import { routeAction, GuidedEmpty } from '../onboarding/empty'
import { isNotFound } from '../../lib/problem'
import { ErrorState } from '../../ui'

export type NoRunProps = { repo: string; error: unknown; onRetry: () => void }

/** In place of a run that is not here: the way on when there is none for this reader, else what went wrong with the question for it. */
export const NoRun = ({ repo, error, onRetry }: NoRunProps) =>
  isNotFound(error) ? (
    <GuidedEmpty
      title="This run could not be found"
      why="It may be private, deleted, or the link is wrong."
      action={routeAction({ name: 'repo', repo, tab: 'runs' }, 'Open the repository runs')}
    />
  ) : (
    <ErrorState error={error} onRetry={onRetry} />
  )
