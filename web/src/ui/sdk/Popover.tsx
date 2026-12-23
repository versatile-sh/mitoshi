import { useState } from 'react'
import { Popover as Root, PopoverContent, PopoverTrigger } from '@ui-sdk/react/popover'
import { AutoHeight } from '../AutoHeight'
import { Icon } from '../Icon'
import type { OpenOnMount } from '../lazy'
import type { PopoverPlacement, PopoverProps } from '../Popover'
import { Tooltip } from '../Tooltip'
import { usePressed } from './pressed'
import './sdk.css'

export type { PopoverPlacement, PopoverProps }

type Spot = { side: 'bottom' | 'right' | 'top'; align: 'start' | 'end' }

const spots: Record<PopoverPlacement, Spot> = {
  start: { side: 'bottom', align: 'start' },
  end: { side: 'bottom', align: 'end' },
  right: { side: 'right', align: 'start' },
  'right-end': { side: 'right', align: 'end' },
  'top-start': { side: 'top', align: 'start' },
  'top-end': { side: 'top', align: 'end' },
}

export const Popover = ({
  label,
  trigger,
  triggerClassName,
  triggerName,
  title,
  tip,
  tipPlacement = 'right',
  tipWhenCut = false,
  placement = 'start',
  caret = true,
  openOnMount = false,
  children,
}: PopoverProps & OpenOnMount) => {
  const [open, setOpen] = useState(openOnMount)
  const { side, align } = spots[placement]
  const [shut] = useState(() => () => setOpen(false))
  const pressed = usePressed(shut)
  const change = (next: boolean): void => {
    pressed.onOpenChange(next)
    setOpen(next)
  }
  return (
    <div className="popover" data-slot="popover-host">
      <Root open={open} onOpenChange={change}>
        <Tooltip title={tip ?? ''} placement={tipPlacement} disabled={!tip || open} whenCut={tipWhenCut}>
          {(bind) => (
            <PopoverTrigger
              {...bind}
              className={['popover-trigger', triggerClassName ?? ''].filter(Boolean).join(' ')}
              aria-label={triggerName === undefined ? label : (triggerName ?? undefined)}
              title={title}
            >
              {trigger}
              {caret ? <Icon name="chevron-down" size={12} className="popover-caret" /> : null}
            </PopoverTrigger>
          )}
        </Tooltip>
        <PopoverContent aria-label={label} side={side} align={align} sideOffset={4} {...pressed.place}>
          <AutoHeight>{children(pressed.close)}</AutoHeight>
        </PopoverContent>
      </Root>
    </div>
  )
}
