import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'
import { createPortal } from 'react-dom'
import { MOTION } from '../lib/motion'
import { followRows } from './rowLink'
import { closeNow, openTooltip, subscribeTooltip, type OpenTip, type TipWords } from './tooltipStore'
import { useLinger } from './useLinger'

const EDGE = 8

const originOf = ({ placement, align }: TipWords): readonly [string, string] => {
  if (placement === 'right') return ['0px', '-50%']
  const x = align === 'start' ? '0px' : align === 'end' ? '-100%' : '-50%'
  return [x, placement === 'above' ? '-100%' : '0px']
}

const Bubble = ({ tip, closing }: { tip: OpenTip; closing: boolean }) => {
  const { spot, words } = tip
  const ref = useRef<HTMLDivElement>(null)
  const [shift, setShift] = useState(0)
  useLayoutEffect(
    function keepInTheWindow() {
      const box = ref.current?.getBoundingClientRect()
      if (!box) return
      const max = document.documentElement.clientWidth - EDGE
      setShift((was) => {
        const start = box.left - was
        const end = box.right - was
        return end > max ? max - end : start < EDGE ? EDGE - start : 0
      })
    },
    [spot, words],
  )
  const [ox, oy] = originOf(words)
  return createPortal(
    <div
      ref={ref}
      role="tooltip"
      className="tip"
      data-placement={words.placement}
      {...(closing ? { 'data-closing': '' } : {})}
      style={{
        insetInlineStart: spot.x,
        insetBlockStart: spot.y,
        translate: `calc(${ox} + ${shift}px) ${oy}`,
      }}
    >
      <span className="tip-title">{words.title}</span>
      {words.description ? <span className="tip-text">{words.description}</span> : null}
    </div>,
    document.body,
  )
}

const none = () => null

/** Draws the one tooltip of the page and takes a click on what has one to the link of its row; mounted once, beside the pages. It closes by itself when its element leaves the screen. */
export const TooltipLayer = () => {
  const open = useSyncExternalStore(subscribeTooltip, openTooltip, none)
  const [tip, setTip] = useState(open)
  if (open !== null && open !== tip) setTip(open)
  const shown = useLinger(open !== null, MOTION.out)
  const at = open?.at
  useEffect(followRows, [])
  useEffect(
    function closeWithItsElement() {
      if (!(at instanceof Element)) return undefined
      const seen = new IntersectionObserver((entries) => {
        if (entries.some((e) => !e.isIntersecting)) closeNow()
      })
      seen.observe(at)
      return () => seen.disconnect()
    },
    [at],
  )
  return shown && tip ? <Bubble key={tip.turn} tip={tip} closing={open === null} /> : null
}
