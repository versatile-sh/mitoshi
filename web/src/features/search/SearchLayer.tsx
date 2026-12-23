import { Suspense, useCallback, useEffect, useRef, useState } from 'react'
import { useAppDispatch, useAppSelector, useAppStore } from '../../app/hooks'
import { setPalette } from '../../app/uiSlice'
import { whenIdle } from '../../lib/idle'
import { MOTION } from '../../lib/motion'
import { part } from '../../lib/part'
import { Boundary, Palette, useLinger } from '../../ui'
import { holdKeys, takeKeys } from './early'

const load = () => import('./Search')
const Search = part(load, (m) => m.Search)

/** Brings all the code of the search, which is drawn only then and in one go: what a Suspense has waited for, React holds back for 300 ms more. */
const bring = async (): Promise<void> => {
  await Promise.all([Search.warm(), Palette.warm()])
}

/** Tells one opening from the next, so that each reads anew what is on screen, also while the one before it still fades out. */
const useOpening = (open: boolean): number => {
  const [last, setLast] = useState({ open, count: 0 })
  if (last.open !== open) setLast({ open, count: last.count + (open ? 1 : 0) })
  return last.count
}

/** Mounts the search over the whole app while it is open, and brings its code while the browser is idle; from then on it remembers the places that are opened. */
export const SearchLayer = () => {
  const store = useAppStore()
  const dispatch = useAppDispatch()
  const early = useRef('')
  const typed = useCallback(() => early.current, [])
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const shown = useLinger(open, MOTION.out)
  const opening = useOpening(open)
  const [here, setHere] = useState(Search.isWarm)
  const close = useCallback(() => dispatch(setPalette(false)), [dispatch])
  useEffect(
    function openWhatWasAskedBefore() {
      takeKeys((text) => {
        early.current = text
        dispatch(setPalette(true))
      })
    },
    [dispatch],
  )
  useEffect(
    function bringTheSearch() {
      let stop: (() => void) | null = null
      let gone = false
      const cancel = whenIdle(() => {
        void Promise.all([load(), bring()]).then(
          ([m]) => {
            if (gone) return
            stop = m.keepPlaces(store)
            setHere(true)
          },
          () => undefined,
        )
      })
      return () => {
        gone = true
        cancel()
        stop?.()
      }
    },
    [store],
  )
  useEffect(
    function bringTheFieldAndKeepWhatIsTyped() {
      if (!open) return undefined
      void bring().then(() => setHere(true), close)
      const stop = holdKeys(
        early.current,
        (text) => {
          early.current = text
        },
        close,
      )
      return () => {
        stop()
        early.current = ''
      }
    },
    [open, close],
  )
  return shown && here ? (
    <Boundary fallback={null} resetKey={open} onError={close}>
      <Suspense fallback={null}>
        <Search key={opening} typed={typed} />
      </Suspense>
    </Boundary>
  ) : null
}
