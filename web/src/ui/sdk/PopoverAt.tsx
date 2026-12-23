import { useEffect, useState } from 'react'
import { createPopoverController, Popover, PopoverContent } from '@ui-sdk/react/popover'
import { focusedByKeyboard } from '../../lib/keyboardFocus'
import { AutoHeight } from '../AutoHeight'
import type { PopoverAtProps } from '../PopoverAt'
import { useKept } from '../useKept'
import './sdk.css'

const isPressOn = (anchor: HTMLElement | null, event: Event | undefined): boolean => {
  const to = event?.type === 'focusout' && event instanceof FocusEvent ? event.relatedTarget : event?.target
  return anchor !== null && to instanceof Node && anchor.contains(to) && !focusedByKeyboard(anchor)
}

export const PopoverAt = ({ open, at, label, onClose, children }: PopoverAtProps) => {
  const [popover] = useState(() => createPopoverController())
  const shown = useKept(open, children)
  useEffect(
    function openBelowIt() {
      const anchor = open ? document.getElementById(at) : null
      if (!anchor) return undefined
      void popover.open({ anchor })
      return () => void popover.close()
    },
    [popover, open, at],
  )
  return (
    <Popover
      controller={popover}
      onOpenChange={(next, details) => {
        if (next || details.reason === 'imperative') return
        if (isPressOn(document.getElementById(at), details.event)) details.cancel()
        else onClose()
      }}
    >
      <PopoverContent
        aria-label={label}
        side="bottom"
        align="start"
        sideOffset={4}
        collisionPadding={8}
        finalFocus={() => document.getElementById(at)}
      >
        <AutoHeight>{shown(onClose)}</AutoHeight>
      </PopoverContent>
    </Popover>
  )
}
