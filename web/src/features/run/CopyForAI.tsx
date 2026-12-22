import { useClipboard } from '../../lib/clipboard'
import type { Analysis } from '../../model/types'
import { Button, Tooltip } from '../../ui'
import { useLazyE2eCausesQuery } from '../e2e/e2eApi'
import { resultsForAI } from './resultsForAI'

/** Copies the analysis of a run with the causes of its failed tests, which are read when somebody asks for them. */
export const CopyForAI = ({ analysis }: { analysis: Analysis }) => {
  const [copied, copy] = useClipboard()
  const [read] = useLazyE2eCausesQuery()
  const { repo, id, attempt } = analysis.run
  const results = async (): Promise<string> =>
    resultsForAI(analysis, (await read({ repo, id, attempt }, true)).data)
  return (
    <Tooltip title="Copy the results of this run and its failed tests as JSON, ready to paste into an AI assistant">
      {(bind) => (
        <Button
          {...bind}
          variant="primary"
          icon={copied ? 'check' : 'copy'}
          onClick={() => void copy(results())}
          aria-live="polite"
        >
          {copied ? 'Copied' : 'Results for AI'}
        </Button>
      )}
    </Tooltip>
  )
}
