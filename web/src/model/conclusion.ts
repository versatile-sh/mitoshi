type Concluded = { conclusion?: string | null | undefined }

/** True for a conclusion that means the work failed: a failure or a timeout. */
export const isFailedConclusion = (conclusion: string | null | undefined): boolean =>
  conclusion === 'failure' || conclusion === 'timed_out'

/** True when the item has finished and passed. */
export const isPassedItem = (item: Concluded & { status?: string | undefined }): boolean =>
  item.status === 'completed' && item.conclusion === 'success'

/** True when the item passed or failed. One that was cancelled or skipped says nothing about the code, so no rate counts it. */
export const hasResult = (item: Concluded & { status?: string | undefined }): boolean =>
  isPassedItem(item) || isFailedItem(item)

/** True when the item has finished and its conclusion is a failure or a timeout. */
export const isFailedItem = (item: Concluded & { status?: string | undefined }): boolean =>
  item.status === 'completed' && isFailedConclusion(item.conclusion)

/** True when the conclusion is failed, ignoring the status; for items that carry no status. */
export const hasFailedConclusion = (item: Concluded): boolean => isFailedConclusion(item.conclusion)
