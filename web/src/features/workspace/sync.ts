import { useAppSelector } from '../../app/hooks'
import { usePreferencesQuery } from './api'

const NOTHING = {}

/** Loads the person's preferences once the server says it keeps them, and again when the window gets the focus, because another window may have changed them. The answer reaches the store by itself. */
export const usePreferencesSync = (): void => {
  const remote = useAppSelector((s) => s.workspace.remote)
  usePreferencesQuery(undefined, { skip: !remote, refetchOnFocus: true, selectFromResult: () => NOTHING })
}
