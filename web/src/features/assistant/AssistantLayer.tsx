import { Suspense, useState } from 'react'
import { part } from '../../lib/part'
import { Boundary } from '../../ui'
import { closeAssistant, useAssistantPanel } from './panel'

const AssistantDrawer = part(
  () => import('./AssistantDrawer'),
  (m) => m.AssistantDrawer,
)

/** Mounts the assistant drawer once at the shell; its code loads the first time the panel opens and never when the assistant is off. Code that cannot be loaded closes it again. */
export const AssistantLayer = () => {
  const { open } = useAssistantPanel()
  const [seen, setSeen] = useState(false)
  if (open && !seen) setSeen(true)
  return (
    <Boundary fallback={null} resetKey={open} onError={closeAssistant}>
      <Suspense fallback={null}>{seen ? <AssistantDrawer /> : null}</Suspense>
    </Boundary>
  )
}
