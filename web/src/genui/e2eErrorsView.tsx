import { ErrorRows, ErrorTestRows, HIDDEN_TEXT } from '../features/e2e/ErrorRows'
import { Empty, Note } from '../ui'
import type { E2EErrorsResult, E2EErrorTestLine } from './e2eErrorsGuard'
import { Showing } from './e2eViews'

const testOf = ({ title, ...t }: E2EErrorTestLine) => ({ ...t, title_path: title.split(' › ') })

/** The errors of browser tests over a time range, or one error with the tests that had it. */
export const E2EErrorsView = ({ data }: { data: E2EErrorsResult }) => {
  const [first] = data.errors
  if (!first)
    return (
      <Empty title={data.tests ? 'No run of this time range had this error' : 'No browser test failed'}>
        Only stored runs of the time range are counted.
      </Empty>
    )
  return (
    <div className="genui-stack genui-e2e">
      {data.can_read_text ? null : <Note icon="shield">{HIDDEN_TEXT}</Note>}
      <ErrorRows errors={data.errors} fleet />
      <Showing shown={data.errors.length} of={data.total} noun="error" />
      {data.tests ? (
        <>
          <ErrorTestRows repo={first.repo} tests={data.tests.map(testOf)} />
          <Showing shown={data.tests.length} of={data.tests_total ?? 0} noun="test" />
        </>
      ) : null}
    </div>
  )
}
