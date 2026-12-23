import { DEPENDABOT } from '../../lib/workflow'
import { GuidedEmpty, useUnfilterAction } from '../onboarding/empty'

/** Whether a page is narrowed to runs that no workflow file of a repository describes. */
export const isWithoutFile = (workflow: string | undefined): boolean => workflow === DEPENDABOT

/** In place of a list of changes to such runs. A wider range holds nothing to change either, so only the filter can be cleared. */
export const NoFile = () => (
  <GuidedEmpty
    title={`Nothing to change for ${DEPENDABOT}`}
    why="GitHub decides how its updates run, no workflow file does. What they take is counted in Trends and Cost."
    action={useUnfilterAction()}
  />
)
