import { useState } from 'react'

export const useClipboard = (): [boolean, (text: string) => Promise<void>] => {
  const [copied, setCopied] = useState(false)
  const copy = async (text: string): Promise<void> => {
    try {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }
  return [copied, copy]
}
