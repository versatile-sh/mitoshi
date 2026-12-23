import { useMemo } from 'react'
import { useRouteFact, type Route } from '../../../app/route'
import type { Groups } from '../groups'

const listed = (keys: readonly string[] | undefined): string => (keys ?? []).join('\n')

const openIn = (r: Route): string => (r.name === 'run' ? listed(r.open) : '')

const shutIn = (r: Route): string => (r.name === 'run' ? listed(r.shut) : '')

const keysOf = (list: string): string[] => (list === '' ? [] : list.split('\n'))

/** The groups the address of a run forces open or closed: the same object until they change, so that no other part of the address draws a list again. */
export const useAddressGroups = (): Groups => {
  const open = useRouteFact(openIn)
  const shut = useRouteFact(shutIn)
  return useMemo(() => ({ open: keysOf(open), shut: keysOf(shut) }), [open, shut])
}
