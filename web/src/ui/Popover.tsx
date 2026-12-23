import type { ReactNode } from 'react'
import { Icon } from './Icon'
import { lazyTrigger, type Gate } from './lazy'
import { Tooltip, type TooltipPlacement } from './Tooltip'

export type PopoverPlacement = 'start' | 'end' | 'right' | 'right-end' | 'top-start' | 'top-end'

export type PopoverProps = {
  label: string
  trigger: ReactNode
  triggerClassName?: string
  triggerName?: string | null
  title?: string
  tip?: string
  tipPlacement?: TooltipPlacement
  tipWhenCut?: boolean
  placement?: PopoverPlacement
  caret?: boolean
  children: (close: () => void) => ReactNode
}

export type PopoverStaticProps = Omit<PopoverProps, 'children'> & { gate: Gate }

/** The trigger of a popover before its chunk is in; hover, focus or touch fetch the chunk and a click opens it. */
export const PopoverStatic = ({
  label,
  trigger,
  triggerClassName,
  triggerName,
  title,
  tip,
  tipPlacement = 'right',
  tipWhenCut = false,
  caret = true,
  gate,
}: PopoverStaticProps) => (
  <div className="popover" data-slot="popover-host" {...gate.root}>
    <Tooltip title={tip ?? ''} placement={tipPlacement} disabled={!tip} whenCut={tipWhenCut}>
      {(bind) => (
        <button
          {...bind}
          type="button"
          className={['popover-trigger', triggerClassName ?? ''].filter(Boolean).join(' ')}
          aria-label={triggerName === undefined ? label : (triggerName ?? undefined)}
          aria-haspopup="dialog"
          aria-expanded={false}
          title={title}
          onClick={gate.open}
        >
          {trigger}
          {caret ? <Icon name="chevron-down" size={12} className="popover-caret" /> : null}
        </button>
      )}
    </Tooltip>
  </div>
)

/** A button that opens a floating panel anchored to it; the panel's chunk loads on first intent. */
export const Popover = lazyTrigger<PopoverProps>(
  () => import('./sdk/Popover').then((m) => m.Popover),
  PopoverStatic,
)
