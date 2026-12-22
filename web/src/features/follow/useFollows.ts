import { useConfig } from '../../app/config'
import { useFollowsQuery } from './api'
import { isGoing } from './derive'

const LOCAL_MS = 5000
const SERVER_MS = 15_000

/** Asks our own server for the followed runs while one of them goes on, also behind other windows, so the end is told in time. */
export const useFollowWatch = (): void => {
  const { mode } = useConfig()
  const { data } = useFollowsQuery()
  const every = mode === 'demo' || !isGoing(data) ? 0 : mode === 'server' ? SERVER_MS : LOCAL_MS
  useFollowsQuery(undefined, { pollingInterval: every })
}
