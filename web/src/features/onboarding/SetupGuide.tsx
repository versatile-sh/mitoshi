import { lazy, Suspense } from 'react'
import { Cell, Skeleton } from '../../ui'
import { useSetupState } from './setupState'

const SetupGuideBody = lazy(() => import('./SetupGuideBody').then((m) => ({ default: m.SetupGuideBody })))

/** First-run checklist on Home: shown until dismissed and again when reopened from Help; detects each step from the API. */
export const SetupGuide = () => {
  const { dismissed } = useSetupState()
  if (dismissed) return null
  return (
    <Suspense
      fallback={
        <Cell id="setup-guide" title="Set up Mitoshi">
          <Skeleton lines={6} />
        </Cell>
      }
    >
      <SetupGuideBody />
    </Suspense>
  )
}
