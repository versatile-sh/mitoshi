/** How long an item that kept its promise says so before it goes. */
export const DONE_MS = 650

export const pause = (ms: number): Promise<void> => new Promise((resolve) => setTimeout(resolve, ms))

/** What an item says when what it does has failed. */
export const why = (error: unknown): string =>
  error instanceof Error && error.message ? error.message : 'This did not work'
