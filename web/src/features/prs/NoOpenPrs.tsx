import type { EmptyGap } from '../fleet/budget'
import { GuidedEmpty, routeAction } from '../onboarding/empty'

/** Says that no pull request is open, or why Mitoshi cannot tell yet. */
export const NoOpenPrs = ({ gap }: { gap: EmptyGap | null }) => (
  <GuidedEmpty
    title={gap?.title ?? 'No open pull requests'}
    why={gap?.why ?? 'Nothing is waiting on checks or review in the followed repositories.'}
    action={routeAction({ name: 'repos' }, 'Open the repositories')}
  />
)
