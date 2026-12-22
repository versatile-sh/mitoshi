import { useEffect, useRef, useState } from 'react'

const RESET_MS = 1600

const write = async (text: string | Promise<string>): Promise<void> => {
  if (typeof text === 'string' || typeof ClipboardItem === 'undefined')
    return navigator.clipboard.writeText(await text)
  const body = text.then((t) => new Blob([t], { type: 'text/plain' }))
  return navigator.clipboard.write([new ClipboardItem({ 'text/plain': body })])
}

/** Writes text to the clipboard, also one that is still on its way; false when the API is missing or the write is refused. */
export const copyText = async (text: string | Promise<string>): Promise<boolean> => {
  if (typeof navigator === 'undefined' || !navigator.clipboard) return false
  try {
    await write(text)
    return true
  } catch {
    return false
  }
}

/** Copy action plus a transient `copied` flag whose timer is cleared on unmount and on a repeat copy. */
export const useClipboard = (): [boolean, (text: string | Promise<string>) => Promise<void>] => {
  const [copied, setCopied] = useState(false)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const copy = async (text: string | Promise<string>): Promise<void> => {
    const ok = await copyText(text)
    clearTimeout(timer.current)
    setCopied(ok)
    if (ok) timer.current = setTimeout(() => setCopied(false), RESET_MS)
  }
  return [copied, copy]
}
