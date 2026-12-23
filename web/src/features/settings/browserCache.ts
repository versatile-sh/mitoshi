import { forget, readAgain } from '../../api/answers'
import type { AppDispatch, RootState } from '../../app/store'

/** How many answers this browser holds, of the pages on screen and of the ones before. */
export const keptAnswers = ({ api }: RootState): number =>
  Object.values(api.queries).filter((q) => q?.data !== undefined).length

/** Forgets the answers of the pages that are not on screen, and reads the ones on screen again. */
export const forgetAnswers =
  () =>
  (dispatch: AppDispatch, getState: () => RootState): void => {
    for (const q of Object.values(getState().api.queries))
      if (q?.endpointName) dispatch(forget(q.endpointName, q.originalArgs))
    dispatch(readAgain())
  }
