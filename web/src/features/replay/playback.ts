import { useEffect, useRef, useState } from 'react'
import type { ReplayFocus } from '../../app/replayFocus'
import { isModalOpen } from '../../ui'
import { momentOf, nextMoment, type Moment } from './model'
import type { Spot, Step } from './types'

const WRITE_AFTER_MS = 250

/** Where a replay stands: its place, and the exact moment, which a drag of the time line puts between two places. */
export type Now = Spot & { at: number }

const nowOf = (steps: readonly Step[], spot: Spot): Now => ({ ...spot, at: momentOf(steps, spot) })

const keyOf = (s: { step: number; before?: boolean | undefined }): string => `${s.step}${s.before ? 'b' : ''}`

type NowArgs = {
  steps: readonly Step[]
  asked: ReplayFocus
  open: (step: number) => number
  write: (spot: Spot) => void
}

/** The place of a replay. It moves at once; the address follows when it rests, because a browser refuses an address that changes with every key, and an address changed from outside moves it. */
export const useNow = ({
  steps,
  asked,
  open,
  write,
}: NowArgs): [Now, (next: Spot & { at?: number }) => void] => {
  const fromAddress = (): Now => nowOf(steps, { step: open(asked.step), before: asked.before === true })
  const [now, setNow] = useState<Now>(fromAddress)
  const [heard, setHeard] = useState(keyOf(asked))
  const told = useRef([heard])
  const address = keyOf(asked)
  if (address !== heard) {
    setHeard(address)
    if (!told.current.includes(address)) setNow(fromAddress())
  }
  const place = keyOf(now)
  const latest = useRef({ write, now })
  useEffect(() => {
    latest.current = { write, now }
  })
  useEffect(
    function forgetOldAddresses() {
      const at = told.current.indexOf(address)
      told.current = at === -1 ? [address] : told.current.slice(at)
    },
    [address],
  )
  useEffect(
    function writeAddress() {
      if (place === address) return undefined
      const timer = setTimeout(() => {
        told.current = [...told.current, place]
        latest.current.write({ step: latest.current.now.step, before: latest.current.now.before })
      }, WRITE_AFTER_MS)
      return () => clearTimeout(timer)
    },
    [place, address],
  )
  return [now, (next) => setNow({ at: momentOf(steps, next), ...next })]
}

/** Runs the replay like a film from where it stands; it stops at the end, and starts over when it stood there. */
export const usePlay = (moments: readonly Moment[], now: Spot, move: (to: Spot) => void) => {
  const [playing, setPlaying] = useState(false)
  const next = playing ? nextMoment(moments, now) : null
  if (playing && next === null) setPlaying(false)
  const go = useRef(move)
  useEffect(() => {
    go.current = move
  })
  const { wait = 0 } = next ?? {}
  const step = next?.spot.step ?? 0
  const before = next?.spot.before ?? false
  useEffect(
    function playOn() {
      if (step === 0) return undefined
      const timer = setTimeout(() => go.current({ step, before }), wait)
      return () => clearTimeout(timer)
    },
    [step, before, wait],
  )
  const toggle = () => {
    const first = moments[0]
    if (!playing && first && nextMoment(moments, now) === null)
      move({ step: first.step, before: first.before })
    setPlaying(!playing)
  }
  return { playing, toggle, stop: () => setPlaying(false) }
}

/** A value that is taken at once after a rest and at most every `ms` while it changes fast; the last one always comes. */
export const usePaced = <T>(wanted: T, ms: number): T => {
  const [shown, setShown] = useState(wanted)
  const last = useRef(-Infinity)
  useEffect(
    function follow() {
      if (Object.is(wanted, shown)) return undefined
      const timer = setTimeout(
        () => {
          last.current = performance.now()
          setShown(wanted)
        },
        Math.max(0, last.current + ms - performance.now()),
      )
      return () => clearTimeout(timer)
    },
    [wanted, shown, ms],
  )
  return shown
}

export type ReplayKeys = Record<'ArrowLeft' | 'ArrowRight' | 'Home' | 'End' | ' ' | 'b', () => void>

const isKey = (keys: ReplayKeys, key: string): key is keyof ReplayKeys => Object.hasOwn(keys, key)

const OWN_ARROWS = '[role="tablist"], [role="radiogroup"], [role="menu"], select, textarea, video'

const taken = (e: KeyboardEvent): boolean => {
  const at = e.target
  if (!(at instanceof HTMLElement)) return false
  if (at.isContentEditable || at.closest(OWN_ARROWS)) return true
  if (at instanceof HTMLInputElement && at.type !== 'range') return true
  return e.key === ' ' && at.closest('button, a, summary, [role="button"]') !== null
}

/** The keys of a replay, from anywhere on its page except where they already mean something: a field, a strip of tabs, a dialog. */
export const useReplayKeys = (keys: ReplayKeys): void => {
  const latest = useRef(keys)
  useEffect(() => {
    latest.current = keys
  })
  useEffect(function listen() {
    const onKey = (e: KeyboardEvent) => {
      const { current: does } = latest
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey || e.shiftKey) return
      if (!isKey(does, e.key) || taken(e) || isModalOpen()) return
      e.preventDefault()
      does[e.key]()
    }
    addEventListener('keydown', onKey)
    return () => removeEventListener('keydown', onKey)
  }, [])
}
