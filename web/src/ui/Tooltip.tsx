import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type FocusEvent,
  type PointerEvent,
  type ReactNode,
} from 'react'
import { createPortal } from 'react-dom'
import { MOTION } from '../lib/motion'
import { closeNow, isTooltipOpen, requestClose, requestOpen, subscribeTooltip } from './tooltipStore'
import { useLinger } from './useLinger'
import { focusedByKeyboard } from '../lib/keyboardFocus'

export type TooltipPlacement = 'above' | 'below' | 'right'
export type TooltipAlign = 'start' | 'center' | 'end'

export type TooltipBind = {
  onPointerEnter: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onFocus: (e: FocusEvent<HTMLElement>) => void
  onBlur: () => void
  'aria-describedby': string | undefined
}

export type TooltipProps = {
  title: ReactNode
  description?: ReactNode
  placement?: TooltipPlacement
  align?: TooltipAlign
  disabled?: boolean
  whenCut?: boolean
  children: (bind: TooltipBind) => ReactNode
}

type Spot = { x: number; y: number }

const GAP = 8
const EDGE = 8

const spotOf = (el: HTMLElement, placement: TooltipPlacement, align: TooltipAlign): Spot => {
  const r = el.getBoundingClientRect()
  if (placement === 'right') return { x: r.right + GAP, y: r.top + r.height / 2 }
  const x = align === 'start' ? r.left : align === 'end' ? r.right : r.left + r.width / 2
  return { x, y: placement === 'above' ? r.top - GAP : r.bottom + GAP }
}

const originOf = (placement: TooltipPlacement, align: TooltipAlign): string => {
  if (placement === 'right') return '0px -50%'
  const x = align === 'start' ? '0px' : align === 'end' ? '-100%' : '-50%'
  return `${x} ${placement === 'above' ? '-100%' : '0px'}`
}

const Bubble = ({
  spot,
  placement,
  align,
  closing,
  children,
}: {
  spot: Spot
  placement: TooltipPlacement
  align: TooltipAlign
  closing: boolean
  children: ReactNode
}) => {
  const ref = useRef<HTMLDivElement>(null)
  const [shift, setShift] = useState(0)
  useLayoutEffect(() => {
    const r = ref.current?.getBoundingClientRect()
    if (!r) return
    const max = document.documentElement.clientWidth - EDGE
    setShift(r.right > max ? max - r.right : r.left < EDGE ? EDGE - r.left : 0)
  }, [spot])
  const [ox, oy] = originOf(placement, align).split(' ')
  return createPortal(
    <div
      ref={ref}
      role="tooltip"
      className="tip"
      data-placement={placement}
      {...(closing ? { 'data-closing': '' } : {})}
      style={{
        insetInlineStart: spot.x,
        insetBlockStart: spot.y,
        translate: `calc(${ox} + ${shift}px) ${oy}`,
      }}
    >
      {children}
    </div>,
    document.body,
  )
}

type Room = { scrollWidth: number; clientWidth: number }

type Clipped = Room & {
  matches: (selector: string) => boolean
  querySelector: (selector: string) => Room | null
}

/** Whether an element, or the `.clip` inside of it, had to cut its text. */
export const isCut = (el: Clipped): boolean => {
  const text = el.matches('.clip') ? el : (el.querySelector('.clip') ?? el)
  return text.scrollWidth > text.clientWidth
}

/** The one tooltip primitive: opens after 600 ms, closes after 100 ms, one at a time, never on touch. With `whenCut` it only speaks when its text did not fit. */
export const Tooltip = ({
  title,
  description,
  placement = 'above',
  align = 'center',
  disabled = false,
  whenCut = false,
  children,
}: TooltipProps) => {
  const id = useId()
  const target = useRef<HTMLElement | null>(null)
  const [spot, setSpot] = useState<Spot | null>(null)
  const open = useSyncExternalStore(
    subscribeTooltip,
    () => isTooltipOpen(id),
    () => false,
  )
  const shown = useLinger(open && !disabled, MOTION.out)
  const arm = (el: HTMLElement) => {
    if (whenCut && !isCut(el)) return
    target.current = el
    setSpot(spotOf(el, placement, align))
    requestOpen(id)
  }
  const bind: TooltipBind = {
    onPointerEnter: (e) => {
      if (disabled || e.pointerType === 'touch') return
      arm(e.currentTarget)
    },
    onPointerLeave: () => requestClose(id),
    onFocus: (e) => {
      if (disabled || !focusedByKeyboard(e.currentTarget)) return
      arm(e.currentTarget)
    },
    onBlur: () => closeNow(),
    'aria-describedby': disabled ? undefined : `${id}-d`,
  }
  return (
    <>
      {children(bind)}
      {disabled ? null : (
        <span id={`${id}-d`} hidden>
          {title}
          {description ? `. ${typeof description === 'string' ? description : ''}` : ''}
        </span>
      )}
      {shown && spot ? (
        <Bubble spot={spot} placement={placement} align={align} closing={!open || disabled}>
          <span className="tip-title">{title}</span>
          {description ? <span className="tip-text">{description}</span> : null}
        </Bubble>
      ) : null}
    </>
  )
}
