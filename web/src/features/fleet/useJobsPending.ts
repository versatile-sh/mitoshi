import { useSyncQuery } from '../../api/api'
import { useConfig } from '../../app/config'
import { useActiveOrg } from '../workspace/org'

/** Whether the jobs of the runs in view, of `repo` alone when given, are still being read, so that a missing wait or cost says nothing yet. */
export const useJobsPending = (repo: string | null = null): boolean => {
  const { mode } = useConfig()
  const org = useActiveOrg()
  const { data } = useSyncQuery({ org }, { skip: mode === 'demo' })
  return (data ?? []).some((s) => s.syncing && (repo === null || s.repo.toLowerCase() === repo.toLowerCase()))
}
