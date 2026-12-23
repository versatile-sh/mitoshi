import { useDeferredValue, useEffect, useState, useSyncExternalStore, type ReactNode } from 'react'
import { useShowsBefore } from '../api/quiet'
import { onPlace, pathOf, place } from '../app/address'
import { useRefreshBusy } from '../app/refresh'
import { useSearch } from '../app/urlState'
import { MOTION } from '../lib/motion'

const path = (): string => pathOf(place())

const useChoice = (): string => {
  const at = useSyncExternalStore(onPlace, path)
  const common = useSearch()
  return useDeferredValue(`${at}${common}`)
}

const useAwaited = (): boolean => {
  const choice = useChoice()
  const waits = useShowsBefore()
  const [answered, setAnswered] = useState(choice)
  useEffect(
    function comeToRest() {
      if (waits) return undefined
      const timer = setTimeout(() => setAnswered(choice), MOTION.unseen)
      return () => clearTimeout(timer)
    },
    [choice, waits],
  )
  return waits && answered !== choice
}

/** The bar above the content. Its line runs only for what the reader has just done: a click refresh that settles, or a page, a range or a filter whose answer is on its way. The page under it is muted meanwhile, because it still shows the answer to the choice before. */
export const ShellTop = ({ children }: { children: ReactNode }) => {
  const refreshing = useRefreshBusy()
  const awaited = useAwaited()
  return (
    <div className="shell-top" data-fetching={awaited ? 'choice' : refreshing ? 'refresh' : undefined}>
      {children}
    </div>
  )
}
