import { createContext, useContext, useMemo, type ReactNode } from 'react'
import { isPlainRecord } from '../../lib/record'
import { useRawConfigQuery } from '../settings/api'
import { readParts, type ExtensionParts } from './read'

const Parts = createContext<ExtensionParts>({ panels: [], links: [] })

/** Gives the pages the panels and links of the extensions in force. The stream of the page says when they changed, so that a folder that is dropped shows without a reload. */
export const ExtensionPartsProvider = ({ children }: { children: ReactNode }) => {
  const { found } = useRawConfigQuery(undefined, {
    selectFromResult: ({ data }) => ({ found: isPlainRecord(data) ? data['extensions'] : null }),
  })
  const parts = useMemo(() => readParts(found), [found])
  return <Parts.Provider value={parts}>{children}</Parts.Provider>
}

/** The panels and links of the extensions in force. */
export const useExtensionParts = (): ExtensionParts => useContext(Parts)
