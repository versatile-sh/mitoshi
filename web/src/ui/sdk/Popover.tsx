import { useState } from 'react'
import { Popover as Root, PopoverContent, PopoverTrigger } from '@ui-sdk/react/popover'
import { Icon } from '../Icon'
import type { PopoverPlacement, PopoverProps } from '../Popover'
import { Tooltip } from '../Tooltip'

export type { PopoverPlacement, PopoverProps }

type Spot = { side: 'bottom' | 'right'; align: 'start' | 'end' }

const spots: Record<PopoverPlacement, Spot> = {
  start: { side: 'bottom', align: 'start' },
  end: { side: 'bottom', align: 'end' },
  right: { side: 'right', align: 'start' },
  'right-end': { side: 'right', align: 'end' },
}

export const Popover = ({
  label,
  trigger,
  triggerClassName,
  title,
  tip,
  tipPlacement = 'right',
  placement = 'start',
  caret = true,
  children,
}: PopoverProps) => {
  const [open, setOpen] = useState(false)
  const { side, align } = spots[placement]
  return (
    <div data-slot="popover-host">
      <Root open={open} onOpenChange={setOpen}>
        <Tooltip title={tip ?? ''} placement={tipPlacement} disabled={!tip || open}>
          {(bind) => (
            <PopoverTrigger
              {...bind}
              className={['popover-trigger', triggerClassName ?? ''].filter(Boolean).join(' ')}
              aria-label={label}
              title={title}
            >
              {trigger}
              {caret ? <Icon name="chevron-down" size={12} /> : null}
            </PopoverTrigger>
          )}
        </Tooltip>
        <PopoverContent aria-label={label} side={side} align={align} sideOffset={4}>
          {children(() => setOpen(false))}
        </PopoverContent>
      </Root>
    </div>
  )
}
