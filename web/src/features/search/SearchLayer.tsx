import { Suspense, useCallback, useEffect, useRef } from 'react'
import { useAppDispatch, useAppSelector, useAppStore } from '../../app/hooks'
import { setPalette } from '../../app/uiSlice'
import { whenIdle } from '../../lib/idle'
import { MOTION } from '../../lib/motion'
import { part } from '../../lib/part'
import { Boundary, Palette, useLinger } from '../../ui'
import { holdKeys } from './early'

const load = () => import('./Search')
const Search = part(load, (m) => m.Search)

/** Mounts the search over the whole app while it is open, and brings its code while the browser is idle; from then on it remembers the places that are opened. */
export const SearchLayer = () => {
  const store = useAppStore()
  const dispatch = useAppDispatch()
  const early = useRef('')
  const typed = useCallback(() => early.current, [])
  const open = useAppSelector((s) => s.ui.paletteOpen)
  const shown = useLinger(open, MOTION.out)
  useEffect(
    function bringTheSearch() {
      let stop: (() => void) | null = null
      let gone = false
      const cancel = whenIdle(() => {
        Palette.preload()
        void Promise.all([load(), Search.warm()]).then(
          ([m]) => {
            if (!gone) stop = m.keepPlaces(store)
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
    function keepWhatIsTyped() {
      if (!open) return undefined
      const stop = holdKeys(
        (text) => {
          early.current = text
        },
        () => dispatch(setPalette(false)),
      )
      return () => {
        stop()
        early.current = ''
      }
    },
    [open, dispatch],
  )
  return shown ? (
    <Boundary fallback={null}>
      <Suspense fallback={null}>
        <Search typed={typed} />
      </Suspense>
    </Boundary>
  ) : null
}
