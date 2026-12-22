import { useState } from 'react'
import { LogSearch, type LogsView } from './LogSearch'

/** Search of the job logs of the open repository by text, workflow, job, step and level. */
export const LogsTab = () => {
  const [view, setView] = useState<LogsView>('lines')
  return <LogSearch view={view} onView={setView} />
}
