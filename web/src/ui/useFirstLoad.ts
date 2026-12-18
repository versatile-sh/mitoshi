import { useState } from 'react'

/** True only until a query first settles, so a skeleton belongs to the very first load and never to a refetch. */
export const useFirstLoad = (isLoading: boolean, hasData: boolean): boolean => {
  const [settled, setSettled] = useState(false)
  if ((!isLoading || hasData) && !settled) setSettled(true)
  return isLoading && !hasData && !settled
}
