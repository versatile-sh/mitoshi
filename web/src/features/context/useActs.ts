import { useCallback } from 'react'
import { useAppDispatch } from '../../app/hooks'
import { go } from '../../app/navigate'
import { toggleFavourite } from '../../app/workspaceSlice'
import { copyText } from '../../lib/clipboard'
import { failureMessage } from '../actions/derive'
import { useFollowMutation, useUnfollowMutation } from '../follow/api'
import { repoOfThing } from './addresses'
import { ask } from './asked'
import { copyOf, testOf } from './copies'
import { followFrom } from './followFrom'
import type { Held, TestFacts } from './held'
import type { Act } from './items'
import type { Question } from './Questions'
import { readsOf } from './reads'
import type { Thing } from './target'

/** What was chosen, for which thing and with what is known of it; `line` is the text of a line of a log. */
export type Doing = { act: Act; thing: Thing; held: Held; line?: string }

const copy = async (text: string | Promise<string>): Promise<void> => {
  let refusal: unknown
  const kept =
    typeof text === 'string'
      ? text
      : text.catch((error: unknown) => {
          refusal = error
          throw error
        })
  if (await copyText(kept)) return
  throw refusal instanceof Error ? refusal : new Error('The browser did not allow the copy')
}

const sent = async (answer: Promise<unknown>): Promise<void> => {
  try {
    await answer
  } catch (error) {
    throw new Error(failureMessage(error), { cause: error })
  }
}

const questionOf = (repo: string, test: TestFacts): Question => {
  const { quarantine: held } = test
  return held && !held.expired ? { about: 'lift', repo, held } : { about: 'quarantine', repo, test }
}

/** Does what an item of a menu says, from the menu or from the search. A promise is kept once it is done and rejects with the reason; a change is asked about first. */
export const useActs = (): ((doing: Doing) => Promise<void> | undefined) => {
  const dispatch = useAppDispatch()
  const [follow] = useFollowMutation()
  const [unfollow] = useUnfollowMutation()
  return useCallback(
    ({ act, thing, held, line = '' }) => {
      const reads = readsOf(dispatch)
      const { run, view } = held
      switch (act.kind) {
        case 'copy':
          return copy(copyOf(act.what, { thing, held, line, page: location.href }, reads))
        case 'ask': {
          const { what } = act
          if (thing.kind === 'test')
            return testOf({ thing, held }, reads).then((test) => ask(questionOf(thing.repo, test)))
          if (run && what !== 'quarantine' && what !== 'lift') ask({ about: 'run', ask: what, run, view })
          return undefined
        }
        case 'follow':
          if (!run) return undefined
          return sent(
            (act.on ? follow(followFrom(run, view)) : unfollow({ repo: run.repo, id: run.id })).unwrap(),
          )
        case 'go':
          go(act.to)
          return undefined
        case 'favourite':
          dispatch(toggleFavourite(repoOfThing(thing)))
          return undefined
        default:
          return undefined
      }
    },
    [dispatch, follow, unfollow],
  )
}
