import { useEffect, useState } from 'react'
import { canLoadAgain, loadAgain, loadVersion, versionStore, whenPaused } from '../app/version'
import { lostStore } from '../lib/bring'
import { useExternalStore } from '../lib/externalStore'
import { Button, Icon, Toast } from '../ui'

const SHOW_AFTER_MS = 700
const LOOK_AGAIN_MS = 10_000

const nothing = (): void => undefined

const WORDS = {
  updated: ['Mitoshi was updated', 'The new version loads when you pause.'],
  dropped: [
    'The connection dropped for a moment',
    'A part of this page is missing. It loads again when you pause.',
  ],
} as const

const againInAPause = (file: string | null): (() => void) => {
  let timer: ReturnType<typeof setTimeout> | undefined
  let stop = nothing
  const wait = (): void => {
    stop = whenPaused(() => {
      void canLoadAgain(file).then((can) => {
        if (can) loadAgain()
        else timer = setTimeout(wait, LOOK_AGAIN_MS)
      })
    })
  }
  wait()
  return () => {
    clearTimeout(timer)
    stop()
  }
}

/** Loads the page anew as soon as the reader pauses, and offers it until then: for a newer version of the app, or for a piece of it that somebody waits for and that never arrived. */
export const VersionNotice = () => {
  const next = useExternalStore(versionStore)
  const lost = useExternalStore(lostStore)
  const [waits, setWaits] = useState(false)
  const why = next !== null ? 'updated' : lost?.wanted ? 'dropped' : null
  const file = lost?.file ?? null
  useEffect(
    function loadInAPause() {
      if (why === null) return undefined
      const stop = next === null ? againInAPause(file) : whenPaused(() => loadVersion(next))
      const timer = setTimeout(() => setWaits(true), SHOW_AFTER_MS)
      return () => {
        clearTimeout(timer)
        stop()
      }
    },
    [why, next, file],
  )
  if (why === null || !waits) return null
  const [title, note] = WORDS[why]
  return (
    <Toast
      icon={<Icon name="refresh" size={18} />}
      actions={<Button onClick={() => (next === null ? loadAgain() : loadVersion(next))}>Load now</Button>}
    >
      <strong className="toast-title">{title}</strong>
      <span className="toast-note">{note}</span>
    </Toast>
  )
}
