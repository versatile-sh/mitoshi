import { useClipboard } from '../../lib/clipboard'
import type { Analysis } from '../../model/types'
import { Button, Tooltip } from '../../ui'

export const CopyForAI = ({ analysis }: { analysis: Analysis }) => {
  const [copied, copy] = useClipboard()
  return (
    <Tooltip
      title="Copy the results of this run as JSON, ready to paste into an AI assistant"
      placement="below"
    >
      {(bind) => (
        <Button
          variant="primary"
          icon={copied ? 'check' : 'copy'}
          onClick={() => void copy(JSON.stringify(analysis, null, 2))}
          aria-live="polite"
          {...bind}
        >
          {copied ? 'Copied' : 'Results for AI'}
        </Button>
      )}
    </Tooltip>
  )
}
