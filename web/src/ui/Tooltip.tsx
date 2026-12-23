import { useEffect, useRef, type FocusEvent, type PointerEvent, type ReactNode } from 'react'
import { focusedByKeyboard } from '../lib/keyboardFocus'
import { textOf } from './textOf'
import {
  closeNow,
  requestClose,
  requestOpen,
  sayTooltip,
  type TipWords,
  type TooltipAlign,
  type TooltipPlacement,
} from './tooltipStore'

export type { TooltipAlign, TooltipPlacement } from './tooltipStore'

export type TooltipBind = {
  onPointerEnter: (e: PointerEvent<HTMLElement>) => void
  onPointerLeave: () => void
  onFocus: (e: FocusEvent<HTMLElement>) => void
  onBlur: () => void
  'aria-description'?: string
  'data-tip'?: ''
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

type Room = { scrollWidth: number; clientWidth: number; scrollHeight: number; clientHeight: number }

type Clipped = Room & {
  matches: (selector: string) => boolean
  querySelectorAll: (selector: string) => Iterable<Room>
}

const LESS_THAN_A_LINE = 6

const TEXTS = '.clip, .btn-label, .chip-key, .chip-value'

const overflows = (text: Room): boolean =>
  text.scrollWidth > text.clientWidth || text.scrollHeight > text.clientHeight + LESS_THAN_A_LINE

/** Whether an element, or one of the texts inside of it, had to cut its words: at the end of its line, after the lines it may have, or all of them where only an icon has room. */
export const isCut = (el: Clipped): boolean => {
  const inside = el.matches('.clip') ? [] : [...el.querySelectorAll(TEXTS)]
  return (inside.length > 0 ? inside : [el]).some(overflows)
}

const spoken = (title: ReactNode, description: ReactNode): string =>
  [textOf(title), textOf(description)].filter(Boolean).join('. ')

/** The one tooltip primitive: opens after 600 ms, closes after 100 ms, one at a time, never on touch. With `whenCut` it only speaks when its text did not fit. `TooltipLayer` draws it, so a row costs its words and nothing else. */
export const Tooltip = ({
  title,
  description,
  placement = 'above',
  align = 'center',
  disabled = false,
  whenCut = false,
  children,
}: TooltipProps) => {
  const words = useRef<TipWords | null>(null)
  useEffect(function sayTheWords() {
    sayTooltip(words, disabled ? null : { title, description, placement, align })
  })
  const arm = (el: HTMLElement) => {
    if (whenCut && !isCut(el)) return
    requestOpen(words, el)
  }
  const speech = disabled || whenCut ? '' : spoken(title, description)
  return children({
    onPointerEnter: (e) => {
      if (disabled || e.pointerType === 'touch') return
      arm(e.currentTarget)
    },
    onPointerLeave: () => requestClose(words),
    onFocus: (e) => {
      if (disabled || !focusedByKeyboard(e.currentTarget)) return
      arm(e.currentTarget)
    },
    onBlur: () => closeNow(),
    ...(speech ? { 'aria-description': speech } : {}),
    ...(disabled ? {} : { 'data-tip': '' }),
  })
}
