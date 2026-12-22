import { useConfig } from '../../app/config'
import { useNow } from '../../lib/now'

/** The time a live view goes by, each second while its run goes; it stands still for the sample run and for a run that is over. */
export const useLiveClock = (over: boolean): number =>
  useNow(useConfig().mode === 'demo' || over ? null : 1000)
