import { Button } from '../../ui'
import { openAssistant, useAssistantPanel } from './panel'

const prefetch = (): void => {
  void import('./AssistantDrawer').catch(() => undefined)
}

/** The top bar button that opens the assistant; its code is fetched when the pointer or the keyboard reaches it. */
export const AssistantButton = () => {
  const { open } = useAssistantPanel()
  return (
    <Button
      id="assistant-button"
      variant="ghost"
      icon="spark"
      aria-label="Ask Mitoshi"
      aria-haspopup="dialog"
      aria-keyshortcuts="a"
      aria-expanded={open}
      onPointerEnter={prefetch}
      onFocus={prefetch}
      onClick={openAssistant}
    />
  )
}
