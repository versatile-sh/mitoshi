import { SetupGuideBody } from './SetupGuideBody'
import { useSetupState } from './setupState'

/** First-run checklist on Home: shown until dismissed and again when reopened from Help; detects each step from the API. */
export const SetupGuide = () => {
  const { dismissed } = useSetupState()
  if (dismissed) return null
  return <SetupGuideBody />
}
