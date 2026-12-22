import { useConfig } from '../../app/config'

const DEMO = 'The demo is read only; run mitoshi serve to change settings.'

/** Why nothing in a section can be changed: the reason of the section itself, or that this is the demo; empty when it can. */
export const useLock = (own = ''): string => {
  const demo = useConfig().mode === 'demo'
  return own || (demo ? DEMO : '')
}
