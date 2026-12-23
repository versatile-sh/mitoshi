import {
  Suspense,
  useEffect,
  useEffectEvent,
  useLayoutEffect,
  useState,
  type ComponentType,
  type HTMLAttributes,
} from 'react'
import { bring } from '../lib/bring'
import { createExternalStore, useExternalStore } from '../lib/externalStore'
import type { Loaded } from '../lib/part'
import { Boundary } from './Boundary'
import { isPopupButton, Landed, slotOf, type Armed, type Pending } from './lazyFocus'

type Loader<P> = () => Promise<ComponentType<P>>

/** The code of a control, which comes apart from the page. Nothing is drawn with it before it is here: what a Suspense has waited for, React holds back for 300 ms more. */
const lateCode = <P extends object>(load: Loader<P>) => {
  const here = createExternalStore<ComponentType<P> | null>(null)
  const come = async (wanted: boolean): Promise<void> => {
    if (here.get() === null) here.set(await bring(load, wanted))
  }
  const ahead: Loaded & { preload: () => void } = {
    warm: () => come(false),
    isWarm: () => here.get() !== null,
    preload: () => void come(false).catch(() => undefined),
  }
  return { here, come, ahead }
}

/** Mounts a `lazyTrigger` implementation already open, so the click that loaded it is not lost. */
export type OpenOnMount = { openOnMount?: boolean }

/** What a static trigger spreads on its root (`root`) and calls on click (`open`). */
export type Gate = {
  root: Pick<HTMLAttributes<HTMLElement>, 'onPointerOver' | 'onFocus' | 'onTouchStart'>
  open: (e?: { currentTarget: Element; detail?: number }) => void
}

/** Mounts a `lazyOverlay` closed before anybody opens it. */
export type Warm = { warm?: boolean }

/** An overlay driven by an `open` prop: its code comes the first time it opens or warms, then it stays mounted for the exit. It is mounted closed and opened in the same frame, so that the first open moves and takes the focus like any later one.
 * One whose code cannot be loaded says that it closed, so that nothing waits for it. */
export const lazyOverlay = <P extends { open: boolean; onClose?: () => void }>(load: Loader<P>) => {
  const code = lateCode(load)
  const Overlay = (props: P & Warm) => {
    const { open } = props
    const wanted = open || props.warm === true
    const [seen, setSeen] = useState(wanted)
    if (wanted && !seen) setSeen(true)
    const here = useExternalStore(code.here)
    const Impl = seen ? here : null
    const [mounted, setMounted] = useState(false)
    const giveUp = (): void => {
      if (open) props.onClose?.()
    }
    const lost = useEffectEvent(giveUp)
    useEffect(
      function bringTheCode() {
        if (seen && !here) void code.come(open).catch(() => lost())
      },
      [seen, here, open],
    )
    useLayoutEffect(
      function openWhatIsMounted() {
        if (Impl) setMounted(true)
      },
      [Impl],
    )
    return Impl ? (
      <Boundary fallback={null} resetKey={open} onError={giveUp}>
        <Suspense fallback={null}>
          <Impl {...props} open={open && mounted} />
        </Suspense>
      </Boundary>
    ) : null
  }
  return Object.assign(Overlay, code.ahead)
}

/** A control with its own trigger: a static trigger shows until a click, and hover, focus or touch bring the code before it. The click mounts the real trigger once its code is here, gives it the focus the static one held and opens it the way any later click does. */
export const lazyTrigger = <P extends object>(
  load: Loader<P & OpenOnMount>,
  Static: ComponentType<P & { gate: Gate }>,
) => {
  const code = lateCode(load)
  const { preload } = code.ahead
  const root: Gate['root'] = { onPointerOver: preload, onFocus: preload, onTouchStart: preload }
  let pending: Pending | null = null
  const take = (): Pending | null => {
    const taken = pending
    pending = null
    return taken
  }
  const Trigger = (props: P) => {
    const [armed, setArmed] = useState<Armed>('idle')
    const Impl = armed === 'idle' ? null : code.here.get()
    const open: Gate['open'] = (e) => {
      const target = e?.currentTarget ?? document.activeElement
      const slot = slotOf(target)
      const click = slot !== null && isPopupButton(target)
      const arm = (): void => setArmed(click ? 'click' : 'open')
      pending = slot ? { slot, click, detail: e?.detail ?? 0 } : null
      if (code.ahead.isWarm()) arm()
      else void code.come(true).then(arm, take)
    }
    const still = <Static {...props} gate={{ root, open }} />
    return Impl ? (
      <Boundary fallback={still} onError={() => setArmed('idle')}>
        <Suspense fallback={still}>
          <Impl key={armed} {...props} openOnMount={armed === 'open'} />
          <Landed take={take} miss={setArmed} />
        </Suspense>
      </Boundary>
    ) : (
      still
    )
  }
  return Object.assign(Trigger, code.ahead)
}
