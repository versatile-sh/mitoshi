import { useVariables } from '../../app/variables'
import { Cell, Page } from '../../ui'
import { useFailedReads } from '../failures/fleetApi'
import { useRepoList } from '../fleet/api'
import { ReadMore } from '../fleet/ReadMore'
import { NoFollowedRepos } from '../onboarding/empty'
import { LogSearch } from './LogSearch'

const NEWEST_ERRORS = 'level:error'

const verb = { done: 'have their logs here', doing: 'Reading', ask: 'Read' }

/** Search over the job logs of every followed repository; it opens with the newest error lines and says which logs it has. */
export const LogsPage = () => {
  const repos = useRepoList()
  const failed = useFailedReads()
  const { repo } = useVariables()
  const unread = failed.reading > 0 || failed.read < failed.total
  return (
    <Page
      title="Logs"
      subtitle="Search the job logs of every followed repository. It opens with the newest errors."
      width="wide"
    >
      <div className={repos.length === 0 ? 'page-body fill-grid' : 'page-body fill-host'}>
        {repos.length === 0 ? (
          <Cell id="logs-none" size="fill" title="Lines">
            <NoFollowedRepos />
          </Cell>
        ) : (
          <LogSearch
            fleet={repo.length !== 1}
            fallback={NEWEST_ERRORS}
            reading={failed.reading}
            reader={
              unread ? (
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
        )}
      </div>
    </Page>
  )
}
