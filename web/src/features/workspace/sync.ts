import { useAppSelector } from '../../app/hooks'
import { usePreferencesQuery } from './api'

/** Loads the person's preferences once the server says it keeps them; the answer reaches the store by itself. */
export const usePreferencesSync = (): void => {
  const remote = useAppSelector((s) => s.workspace.remote)
  usePreferencesQuery(undefined, { skip: !remote })
}
