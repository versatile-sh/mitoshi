import { useState } from 'react'
import { asSentence, toProblem } from '../../lib/problem'
import { usePatchSettingsMutation } from './api'
import { fieldErrors, type SettingsPatch } from './model'
import { refusal } from './stale'

export type Saver = {
  save: (patch: SettingsPatch) => Promise<boolean>
  saving: boolean
  /** What the server refused in the last save, by the path of the value, without the values that were changed since. */
  errors: Record<string, string>
  /** Why the last save was refused as a whole; empty when it was not. */
  problem: string
  notice: string
  /** Forgets what the last save said, and what the server refused of these values, because they hold something else now. */
  touch: (...paths: string[]) => void
}

const whyNot = (error: unknown): string =>
  Object.values(fieldErrors(error)).map(asSentence).join(' ') || refusal(toProblem(error))

/** Sends one change that applies at once, such as a switch, and answers with why it was refused, or with nothing. */
export const useChange = (): ((patch: SettingsPatch) => Promise<string>) => {
  const [send] = usePatchSettingsMutation()
  return async (patch) => {
    const { error } = await send(patch)
    return error ? whyNot(error) : ''
  }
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
      state.error && touched === null && Object.keys(said).length === 0
        ? refusal(toProblem(state.error))
        : '',
    notice,
    touch: (...paths) => {
      setNotice('')
      setTouched((all) => [...(all ?? []), ...paths])
    },
  }
}
