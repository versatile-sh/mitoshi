import { useState } from 'react'
import { toProblem, type Problem } from '../../lib/problem'
import { usePatchSettingsMutation } from './api'
import { fieldErrors, type SettingsPatch } from './model'

export type Saver = {
  save: (patch: SettingsPatch) => Promise<boolean>
  saving: boolean
  /** What the server refused in the last save, by the path of the value, without the values that were changed since. */
  errors: Record<string, string>
  problem: Problem | null
  notice: string
  /** Forgets what the last save said, and what the server refused of these values, because they hold something else now. */
  touch: (...paths: string[]) => void
}

/** Sends a settings patch and keeps its field errors, its problem and its success notice. */
export const useSave = (): Saver => {
  const [run, state] = usePatchSettingsMutation()
  const [notice, setNotice] = useState('')
  const [touched, setTouched] = useState<readonly string[] | null>(null)
  const save = async (patch: SettingsPatch): Promise<boolean> => {
    setNotice('')
    setTouched(null)
    const res = await run(patch)
    if ('error' in res) return false
    setNotice('Saved. The running server applied it.')
    return true
  }
  const said = state.error ? fieldErrors(state.error) : {}
  return {
    save,
    saving: state.isLoading,
    errors: Object.fromEntries(Object.entries(said).filter(([path]) => !touched?.includes(path))),
    problem:
      state.error && touched === null && Object.keys(said).length === 0 ? toProblem(state.error) : null,
    notice,
    touch: (...paths) => {
      setNotice('')
      setTouched((all) => [...(all ?? []), ...paths])
    },
  }
}
