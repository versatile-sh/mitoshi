import { lazy, Suspense, useState, type ComponentType, type HTMLAttributes } from 'react'
import { Boundary } from './Boundary'
import { isPopupButton, Landed, slotOf, type Armed, type Pending } from './lazyFocus'

type Loader<P> = () => Promise<ComponentType<P>>

const retryable = <P extends object>(load: Loader<P>) => {
  const make = () => lazy(() => load().then((component) => ({ default: component })))
  let current = make()
  return { get: () => current, renew: (): void => void (current = make()) }
}

/** Mounts a `lazyTrigger` implementation already open, so the click that loaded it is not lost. */
export type OpenOnMount = { openOnMount?: boolean }

/** What a static trigger spreads on its root (`root`) and calls on click (`open`). */
export type Gate = {
  root: Pick<HTMLAttributes<HTMLElement>, 'onPointerOver' | 'onFocus' | 'onTouchStart'>
  open: (e?: { currentTarget: Element }) => void
}

/** Mounts a `lazyOverlay` closed ahead of its first open, so that open animates like any later one. */
export type Warm = { warm?: boolean }

/** An overlay driven by an `open` prop: its chunk is fetched the first time it opens or warms, then it stays mounted for the exit. */
export const lazyOverlay = <P extends { open: boolean }>(load: Loader<P>) => {
  const impl = retryable(load)
  const Overlay = (props: P & Warm) => {
    const wanted = props.open || props.warm === true
    const [armed, setArmed] = useState(wanted)
    if (wanted && !armed) setArmed(true)
    const Impl = impl.get()
    return armed ? (
      <Boundary fallback={null} resetKey={props.open} onError={impl.renew}>
        <Suspense fallback={null}>
          <Impl {...props} />
        </Suspense>
      </Boundary>
    ) : null
  }
  return Object.assign(Overlay, { preload: (): void => void load().catch(() => undefined) })
}

/** A control with its own trigger: a static trigger shows until intent, hover or focus fetches the chunk, and a click mounts the real trigger, gives it the focus the static one held and opens it the way any later click does. */
export const lazyTrigger = <P extends object>(
  load: Loader<P & OpenOnMount>,
  Static: ComponentType<P & { gate: Gate }>,
  useEager: (props: P) => boolean = () => false,
) => {
  const impl = retryable(load)
  const prefetch = (): void => void load().catch(() => undefined)
  let pending: Pending | null = null
  const take = (): Pending | null => {
    const taken = pending
    pending = null
    return taken
  }
  const Trigger = (props: P) => {
    const eager = useEager(props)
    const [armed, setArmed] = useState<Armed>(eager ? 'closed' : 'idle')
    if (armed === 'idle' && eager) setArmed('closed')
    const gate: Gate = {
      root: { onPointerOver: prefetch, onFocus: prefetch, onTouchStart: prefetch },
      open: (e) => {
        const target = e?.currentTarget ?? document.activeElement
        const slot = slotOf(target)
        const click = slot !== null && isPopupButton(target)
        pending = slot ? { slot, click } : null
        setArmed(click ? 'click' : 'open')
      },
    }
    if (armed === 'idle') return <Static {...props} gate={gate} />
    const Impl = impl.get()
    const fallback = <Static {...props} gate={gate} />
    return (
      <Boundary fallback={fallback} resetKey={armed} onError={impl.renew}>
        <Suspense fallback={fallback}>
          <Impl {...props} openOnMount={armed === 'open'} />
          <Landed take={take} miss={setArmed} />
        </Suspense>
      </Boundary>
    )
  }
  return Trigger
}
