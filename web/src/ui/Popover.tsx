import { useRef, useState, type FocusEvent, type KeyboardEvent, type ReactNode } from 'react'
import { MOTION } from '../lib/motion'
import { AutoHeight } from './AutoHeight'
import { Icon } from './Icon'
import { Tooltip, type TooltipPlacement } from './Tooltip'
import { useLinger } from './useLinger'

export type PopoverPlacement = 'start' | 'end' | 'right' | 'right-end'

export type PopoverProps = {
  label: string
  trigger: ReactNode
  triggerClassName?: string
  title?: string
  tip?: string
  tipPlacement?: TooltipPlacement
  placement?: PopoverPlacement
  caret?: boolean
  children: (close: () => void) => ReactNode
}

type Anchor = { x: number; y: number; w: number }

const anchorOf = (el: HTMLElement, placement: PopoverPlacement): Anchor => {
  const r = el.getBoundingClientRect()
  if (placement === 'right') return { x: r.right + 8, y: r.top, w: r.width }
  if (placement === 'right-end')
    return { x: r.right + 8, y: document.documentElement.clientHeight - r.bottom, w: r.width }
  if (placement === 'end')
    return { x: document.documentElement.clientWidth - r.right, y: r.bottom + 4, w: r.width }
  return { x: r.left, y: r.bottom + 4, w: r.width }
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
  const ref = useRef<HTMLButtonElement>(null)
  const [anchor, setAnchor] = useState<Anchor | null>(null)
  const [open, setOpen] = useState(false)
  const shown = useLinger(open, MOTION.out)
  const close = () => setOpen(false)
  const toggle = () => {
    if (open) close()
    else if (ref.current) {
      setAnchor(anchorOf(ref.current, placement))
      setOpen(true)
    }
  }
  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (!e.currentTarget.contains(e.relatedTarget)) close()
  }
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'Escape' || !open) return
    e.stopPropagation()
    close()
    ref.current?.focus()
  }
  const place =
    anchor === null
      ? undefined
      : placement === 'end'
        ? { insetInlineEnd: anchor.x, insetBlockStart: anchor.y }
        : placement === 'right-end'
          ? { insetInlineStart: anchor.x, insetBlockEnd: anchor.y, ['--pop-min' as string]: `${anchor.w}px` }
          : {
              insetInlineStart: anchor.x,
              insetBlockStart: anchor.y,
              ['--pop-min' as string]: `${anchor.w}px`,
            }

  return (
    <div className="popover" onBlur={onBlur} onKeyDown={onKey}>
      <Tooltip title={tip ?? ''} placement={tipPlacement} disabled={!tip || open}>
        {(bind) => (
          <button
            {...bind}
            ref={ref}
            type="button"
            className={['popover-trigger', triggerClassName ?? ''].filter(Boolean).join(' ')}
            aria-label={label}
            aria-haspopup="dialog"
            aria-expanded={open}
            title={title}
            onClick={toggle}
          >
            {trigger}
            {caret ? <Icon name="chevron-down" size={12} /> : null}
          </button>
        )}
      </Tooltip>
      {shown && anchor ? (
        <div
          className={`popover-pop is-${placement}`}
          style={place}
          role="dialog"
          aria-label={label}
          {...(open ? {} : { 'data-closing': '' })}
        >
          <AutoHeight>{children(close)}</AutoHeight>
        </div>
      ) : null}
    </div>
  )
}
