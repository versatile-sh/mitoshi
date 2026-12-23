import { useEffect, useId, useState, type CSSProperties, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { onPlace } from '../../app/address'
import { MOTION, scrollBehavior } from '../../lib/motion'
import { Button, useLinger } from '../../ui'
import { NARROW, placePopover, type Box } from './placement'
import {
  canGoBack,
  formsOf,
  isLastStop,
  leaveTour,
  skipStop,
  stepTour,
  stopTour,
  useTour,
  type Tour,
} from './tour'
import { findTarget, type TourStop } from './tourSteps'
import './help.css'

const GAP = 12
const POP_WIDTH = 22 * 16
const POP_HEIGHT = 190
const RING = 4
const WAIT_MS = 1_000

const boxOf = (el: Element): Box => {
  const r = el.getBoundingClientRect()
  return { top: r.top, left: r.left, width: r.width, height: r.height }
}

const useTargetBox = (target: Element | null): Box | null => {
  const [box, setBox] = useState<Box | null>(null)
  useEffect(() => {
    if (!target) return undefined
    const narrow = innerWidth < NARROW
    target.scrollIntoView({
      block: narrow ? 'start' : 'center',
      inline: 'nearest',
      behavior: scrollBehavior(),
    })
    const measure = () => setBox(boxOf(target))
    measure()
    let frame = 0
    const queue = () => {
      cancelAnimationFrame(frame)
      frame = requestAnimationFrame(measure)
    }
    addEventListener('resize', queue)
    addEventListener('scroll', queue, true)
    return () => {
      cancelAnimationFrame(frame)
      removeEventListener('resize', queue)
      removeEventListener('scroll', queue, true)
    }
  }, [target])
  return target ? box : null
}

/** A stop with the form of it that is told, and what that points at. */
type Told = { tour: Tour; stop: TourStop; target: Element }

const tellingOf = (tour: Tour): Told | null => {
  for (const stop of formsOf(tour)) {
    const target = findTarget(stop)
    if (target) return { tour, stop, target }
  }
  return null
}

/** What is told at a stop. When the tour had to open another tab, the stop before stays until the new one has what it points at; a stop that finds nothing there is left out. */
const useTold = (tour: Tour): Told | null => {
  const [told, setTold] = useState<Told | null>(null)
  useEffect(
    function waitForTarget() {
      const until = performance.now() + WAIT_MS
      let frame = 0
      const look = () => {
        const next = tellingOf(tour)
        if (next) setTold(next)
        else if (performance.now() > until) skipStop()
        else frame = requestAnimationFrame(look)
      }
      look()
      return () => cancelAnimationFrame(frame)
    },
    [tour],
  )
  return told
}

const focusNext = (pop: HTMLDivElement | null): void =>
  pop?.querySelector<HTMLElement>('[data-tour-next]')?.focus({ preventScroll: true })

const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
  if (e.key === 'ArrowRight') stepTour(1)
  else if (e.key === 'ArrowLeft') stepTour(-1)
}

const Stop = ({ tour: asked, closing }: { tour: Tour; closing: boolean }) => {
  const told = useTold(asked)
  const titleId = useId()
  const textId = useId()
  const box = useTargetBox(told?.target ?? null)

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === 'Escape') stopTour()
    }
    const unhear = onPlace(leaveTour)
    addEventListener('keydown', onKey)
    return () => {
      unhear()
      removeEventListener('keydown', onKey)
    }
  }, [])

  if (!told) return null
  const { tour, stop } = told
  const place = box
    ? placePopover(
        box,
        { width: POP_WIDTH, height: POP_HEIGHT },
        { width: innerWidth, height: innerHeight },
        GAP,
      )
    : ({ kind: 'dock' } as const)
  const style: CSSProperties | undefined =
    place.kind === 'below'
      ? { ['--tour-left' as string]: `${place.left}px`, ['--tour-top' as string]: `${place.top}px` }
      : place.kind === 'above'
        ? { ['--tour-left' as string]: `${place.left}px`, ['--tour-bottom' as string]: `${place.bottom}px` }
        : undefined
  const last = isLastStop(tour)

  return (
    <>
      {box ? (
        <div
          className="tour-ring"
          aria-hidden
          style={{
            ['--tour-top' as string]: `${box.top - RING}px`,
            ['--tour-left' as string]: `${box.left - RING}px`,
            ['--tour-width' as string]: `${box.width + RING * 2}px`,
            ['--tour-height' as string]: `${box.height + RING * 2}px`,
          }}
        />
      ) : null}
      <div
        key={tour.at}
        ref={focusNext}
        className={`tour-pop is-${place.kind}`}
        role="dialog"
        aria-modal="false"
        aria-labelledby={titleId}
        aria-describedby={textId}
        style={style}
        onKeyDown={onKeyDown}
        {...(closing ? { 'data-closing': '', inert: true } : {})}
      >
        <h2 id={titleId} className="tour-title">
          {stop.title}
        </h2>
        <p id={textId} className="tour-text">
          {stop.text}
        </p>
        <footer className="tour-foot">
          <span className="tour-step mono">
            {tour.at + 1} of {tour.stops.length}
          </span>
          <span className="tour-actions">
            {last ? null : (
              <Button variant="ghost" onClick={stopTour}>
                Skip tour
              </Button>
            )}
            {canGoBack(tour) ? <Button onClick={() => stepTour(-1)}>Back</Button> : null}
            <Button data-tour-next="" variant="primary" onClick={last ? stopTour : () => stepTour(1)}>
              {last ? 'Done' : 'Next'}
            </Button>
          </span>
        </footer>
      </div>
    </>
  )
}

/** Non-blocking page tour: a popover anchored to a real element, with Back, Next and Skip. */
export const TourHost = () => {
  const tour = useTour()
  const [retained, setRetained] = useState(tour)
  if (tour && tour !== retained) setRetained(tour)
  const shown = useLinger(tour !== null, MOTION.fast)
  return shown && retained
    ? createPortal(<Stop tour={retained} closing={tour === null} />, document.body)
    : null
}
