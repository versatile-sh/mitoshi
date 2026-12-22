import { createContext, useContext, useMemo, type ReactNode } from 'react'
import { poll } from '../../api/api'
import { isPlainRecord } from '../../lib/record'
import { useRawConfigQuery } from '../settings/api'
import { readParts, type ExtensionParts } from './read'

const LOOK_MS = 15_000

const Parts = createContext<ExtensionParts>({ panels: [], links: [] })

/** Gives the pages the panels and links of the extensions in force, looked at again now and then so that a folder that is dropped shows without a reload. */
export const ExtensionPartsProvider = ({ children }: { children: ReactNode }) => {
  const { found } = useRawConfigQuery(undefined, {
    ...poll(LOOK_MS),
    selectFromResult: ({ data }) => ({ found: isPlainRecord(data) ? data['extensions'] : null }),
  })
  const parts = useMemo(() => readParts(found), [found])
  return <Parts.Provider value={parts}>{children}</Parts.Provider>
}

/** The panels and links of the extensions in force. */
export const useExtensionParts = (): ExtensionParts => useContext(Parts)
