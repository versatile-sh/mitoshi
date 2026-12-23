import { Cell, Page } from '../../ui'
import { useFailedReads } from '../failures/fleetApi'
import { useRepoList } from '../fleet/api'
import { ReadMore } from '../fleet/ReadMore'
import { usePlaceQuery } from '../fleet/usePlaceQuery'
import { NoFollowedRepos } from '../onboarding/empty'
import { LogSearch, type LogsView } from './LogSearch'

const NEWEST_ERRORS = 'level:error'

const verb = { done: 'have their logs here', doing: 'Reading', ask: 'Read' }

/** Search over the job logs of every followed repository; it opens with the newest error lines and says which logs it has. */
export const LogsPage = () => {
  const repos = useRepoList()
  const failed = useFailedReads()
  const [query, change] = usePlaceQuery()
  const view: LogsView = query.get('view') === 'repeated' ? 'repeated' : 'lines'
  const onView = (next: LogsView): void =>
    change((q) => {
      if (next === 'repeated') q.set('view', next)
      else q.delete('view')
    })
  return (
    <Page
      title="Logs"
      subtitle="Search the job logs of every followed repository. It opens with the newest errors."
      width="wide"
    >
      {repos.length === 0 ? (
        <div className="page-body fill-grid">
          <Cell id="logs-none" size="fill" title="Lines">
            <NoFollowedRepos />
          </Cell>
        </div>
      ) : (
        <div className="page-body fill-host">
          <LogSearch
            fleet
            fallback={NEWEST_ERRORS}
            view={view}
            onView={onView}
            reading={failed.reading}
            reader={
              failed.total > 0 ? (
                <ReadMore
                  read={failed.read}
                  total={failed.total}
                  reading={failed.reading}
                  noun="failed"
                  verb={verb}
                  failed
                />
              ) : null
            }
          />
        </div>
      )}
    </Page>
  )
}
