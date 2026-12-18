import { useState } from 'react'
import type { Analysis } from '../../model/types'
import { Button } from '../../ui'

export const CopyForAI = ({ analysis }: { analysis: Analysis }) => {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(analysis, null, 2))
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }
  return (
    <Button
      variant="primary"
      icon={copied ? 'check' : 'copy'}
      onClick={() => void copy()}
      aria-live="polite"
      title="Copy the analysis of this run as JSON, ready to paste into an AI assistant"
    >
      {copied ? 'Copied' : 'Copy for AI'}
    </Button>
  )
}
