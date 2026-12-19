import { useClipboard } from '../../lib/clipboard'
import type { Analysis } from '../../model/types'
import { Button } from '../../ui'

export const CopyForAI = ({ analysis }: { analysis: Analysis }) => {
  const [copied, copy] = useClipboard()
  return (
    <Button
      variant="primary"
      icon={copied ? 'check' : 'copy'}
      onClick={() => void copy(JSON.stringify(analysis, null, 2))}
      aria-live="polite"
      title="Copy the results of this run as JSON, ready to paste into an AI assistant"
    >
      {copied ? 'Copied' : 'Results for AI'}
    </Button>
  )
}
