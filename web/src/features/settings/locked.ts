import { createContext, useContext } from 'react'

export const Locked = createContext('')

/** Why nothing in the open section can be changed; empty when it can. */
export const useLocked = (): string => useContext(Locked)
