import { useClipboard } from '../../lib/clipboard'
import type { Analysis } from '../../model/types'
import { Button, Tooltip } from '../../ui'
import { useLazyDiagnosisQuery } from '../diagnosis/api'
import { useLazyE2eCausesQuery } from '../e2e/e2eApi'
import { resultsForAI } from './resultsForAI'

/** Copies what failed in a run, its analysis and the causes of its failed tests; what is not here yet is read when somebody asks for it. */
export const CopyForAI = ({ analysis }: { analysis: Analysis }) => {
  const [copied, copy] = useClipboard()
  const [readFailures] = useLazyDiagnosisQuery()
  const [readTests] = useLazyE2eCausesQuery()
  const { repo, id, attempt } = analysis.run
  const results = async (): Promise<string> => {
    const run = { repo, id, attempt }
    const [failures, tests] = await Promise.all([readFailures(run, true), readTests(run, true)])
    return resultsForAI(analysis, {
      failures: failures.data && (failures.data.failures ?? []),
      tests: tests.data,
    })
  }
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
