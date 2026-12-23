import { useSyncExternalStore } from 'react'
import { onShared, replaceShared, shared } from './address'

/** The part of the address every page has in common, such as the time range, the refresh and the variables. A change of the page wakes nobody here. */
export const useSearch = (): string => useSyncExternalStore(onShared, shared, shared)

/** Edits the part of the address every page has in common, and wakes every `useSearch` reader. */
export const replaceSearch = replaceShared
