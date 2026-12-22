import { useConfig } from '../../app/config'
import { RELATIVE_TICK_MS, useNow } from '../../lib/now'

/** The time a live view goes by: each second while its run goes and each minute once it is over, so that it never goes back. It stands still for the sample run. */
export const useLiveClock = (over: boolean): number => {
  const demo = useConfig().mode === 'demo'
  const tick = over ? RELATIVE_TICK_MS : 1000
  return useNow(demo ? null : tick)
}
