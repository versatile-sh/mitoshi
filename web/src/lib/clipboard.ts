import { useEffect, useRef, useState } from 'react'

const RESET_MS = 1600

/** Writes text to the clipboard; false when the API is missing or the write is refused. */
export const copyText = async (text: string): Promise<boolean> => {
  if (typeof navigator === 'undefined' || !navigator.clipboard) return false
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    return false
  }
}

/** Copy action plus a transient `copied` flag whose timer is cleared on unmount and on a repeat copy. */
export const useClipboard = (): [boolean, (text: string) => Promise<void>] => {
  const [copied, setCopied] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const copy = async (text: string): Promise<void> => {
    const ok = await copyText(text)
    clearTimeout(timer.current)
    setCopied(ok)
    if (ok) timer.current = setTimeout(() => setCopied(false), RESET_MS)
  }
  return [copied, copy]
}
