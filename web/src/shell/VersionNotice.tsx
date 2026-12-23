import { useEffect, useState } from 'react'
import { loadVersion, versionStore, whenPaused } from '../app/version'
import { useExternalStore } from '../lib/externalStore'
import { Button, Icon, Toast } from '../ui'

const SHOW_AFTER_MS = 700

/** Loads a newer version of the app as soon as the reader pauses, and offers it until then. */
export const VersionNotice = () => {
  const next = useExternalStore(versionStore)
  const [waits, setWaits] = useState(false)
  useEffect(
    function loadInAPause() {
      if (next === null) return undefined
      const stop = whenPaused(() => loadVersion(next))
      const timer = setTimeout(() => setWaits(true), SHOW_AFTER_MS)
      return () => {
        clearTimeout(timer)
        stop()
      }
    },
    [next],
  )
  if (next === null || !waits) return null
  return (
    <Toast
      icon={<Icon name="refresh" size={18} />}
      actions={<Button onClick={() => loadVersion(next)}>Load now</Button>}
    >
      <strong className="toast-title">Mitoshi was updated</strong>
      <span className="toast-note">The new version loads when you pause.</span>
    </Toast>
  )
}
