import { useRef, useState, type FocusEvent, type KeyboardEvent, type ReactNode } from 'react'
import { Icon } from './Icon'

export type PopoverPlacement = 'start' | 'end' | 'right'

export type PopoverProps = {
  label: string
  trigger: ReactNode
  triggerClassName?: string
  title?: string
  placement?: PopoverPlacement
  caret?: boolean
  children: (close: () => void) => ReactNode
}

type Anchor = { x: number; y: number; w: number }

const anchorOf = (el: HTMLElement, placement: PopoverPlacement): Anchor => {
  const r = el.getBoundingClientRect()
  if (placement === 'right') return { x: r.right + 8, y: r.top, w: r.width }
  if (placement === 'end')
    return { x: document.documentElement.clientWidth - r.right, y: r.bottom + 4, w: r.width }
  return { x: r.left, y: r.bottom + 4, w: r.width }
}

export const Popover = ({
  label,
  trigger,
  triggerClassName,
  title,
  placement = 'start',
  caret = true,
  children,
}: PopoverProps) => {
  const ref = useRef<HTMLButtonElement>(null)
  const [anchor, setAnchor] = useState<Anchor | null>(null)
  const close = () => setAnchor(null)
  const toggle = () => {
    if (anchor) close()
    else if (ref.current) setAnchor(anchorOf(ref.current, placement))
  }
  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    if (!e.currentTarget.contains(e.relatedTarget)) close()
  }
  const onKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'Escape' || !anchor) return
    e.stopPropagation()
    close()
    ref.current?.focus()
  }
  const place =
    anchor === null
      ? undefined
      : placement === 'end'
        ? { insetInlineEnd: anchor.x, insetBlockStart: anchor.y }
        : { insetInlineStart: anchor.x, insetBlockStart: anchor.y, ['--pop-min' as string]: `${anchor.w}px` }

  return (
    <div className="popover" onBlur={onBlur} onKeyDown={onKey}>
      <button
        ref={ref}
        type="button"
        className={['popover-trigger', triggerClassName ?? ''].filter(Boolean).join(' ')}
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={anchor !== null}
        title={title}
        onClick={toggle}
      >
        {trigger}
        {caret ? <Icon name="chevron-down" size={12} /> : null}
      </button>
      {anchor ? (
        <div className={`popover-pop is-${placement}`} style={place} role="dialog" aria-label={label}>
          {children(close)}
        </div>
      ) : null}
    </div>
  )
}
