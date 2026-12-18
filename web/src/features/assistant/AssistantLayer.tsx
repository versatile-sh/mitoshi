import { lazy, Suspense, useState } from 'react'
import { useAssistantPanel } from './panel'

const AssistantDrawer = lazy(() => import('./AssistantDrawer').then((m) => ({ default: m.AssistantDrawer })))

/** Mounts the assistant drawer once at the shell; its code loads the first time the panel opens and never when the assistant is off. */
export const AssistantLayer = () => {
  const { open } = useAssistantPanel()
  const [seen, setSeen] = useState(false)
  if (open && !seen) setSeen(true)
  return <Suspense fallback={null}>{seen ? <AssistantDrawer /> : null}</Suspense>
}
