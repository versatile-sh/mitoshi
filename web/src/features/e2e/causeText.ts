const EVERY_ERROR = /^(?:Assertion|Timeout)?Error: (?:Timed out retrying after [^:]*: )?(?=\S)/

/** The text of a cause for one row: `name` is what failed, without the words that start every error, and `about` what it was about. */
export const causeParts = (message: string): { name: string; about: string } => {
  const [first = '', ...rest] = message
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  return { name: first.replace(EVERY_ERROR, ''), about: rest.join(' · ') }
}
