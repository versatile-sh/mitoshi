import { useEffect, useId, useRef, useState, type CSSProperties, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { onPlace } from '../../app/address'
import { MOTION, scrollBehavior } from '../../lib/motion'
import { Button, useLinger } from '../../ui'
import { NARROW, placePopover, type Box } from './placement'
import { canGoBack, isLastStop, stepTour, stopTour, useTour, type TourState } from './tour'
import { findTarget, TOURS } from './tourSteps'
import './help.css'

const GAP = 12
const POP_WIDTH = 22 * 16
const POP_HEIGHT = 190
const RING = 4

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

const onKeyDown = (e: KeyboardEvent<HTMLDivElement>): void => {
  if (e.key === 'ArrowRight') stepTour(1)
  else if (e.key === 'ArrowLeft') stepTour(-1)
}

const Stop = ({ tour, closing }: { tour: NonNullable<TourState>; closing: boolean }) => {
  const stop = TOURS[tour.id][tour.stops[tour.at] ?? 0]
  const titleId = useId()
  const textId = useId()
  const pop = useRef<HTMLDivElement>(null)
  const target = stop ? findTarget(stop) : null
  const box = useTargetBox(target)

  useEffect(() => {
    pop.current?.querySelector<HTMLElement>('[data-tour-next]')?.focus({ preventScroll: true })
  }, [tour.at])

  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key === 'Escape') stopTour()
    }
    const unhear = onPlace(stopTour)
    addEventListener('keydown', onKey)
    return () => {
      unhear()
      removeEventListener('keydown', onKey)
    }
  }, [])

  if (!stop) return null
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
        ref={pop}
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
