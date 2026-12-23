const EVERY_ERROR = /^(?:Assertion|Timeout)?Error: (?:Timed out retrying after [^:]*: )?(?=\S)/
const EXPECTED = /^Expected(?: \w+)?: +(.*[^\s[{(])$/
const RECEIVED = /^Received(?: \w+)?: +(.*[^\s[{(])$/
const FOUND_NOTHING = /^Error: (.+)$/
const A_TEXT = /^["'/]/

const valueIn = (lines: string[], line: RegExp): string | undefined =>
  lines.map((l) => line.exec(l)?.[1]).find(Boolean)

const wish = (lines: string[]): string | undefined => {
  const expected = valueIn(lines, EXPECTED)
  if (!expected) return undefined
  const received = valueIn(lines, RECEIVED)
  const instead = received ? `received ${received}` : valueIn(lines, FOUND_NOTHING)
  if (instead) return `Expected ${expected}, ${instead}`
  return A_TEXT.test(expected) ? `Expected ${expected}` : undefined
}

/** The lines of an error after the first one, which names it. */
export const restOf = (message: string): string => {
  const lines = message.split('\n')
  const first = lines.findIndex((l) => l.trim() !== '')
  const next = lines.findIndex((l, i) => i > first && l.trim() !== '')
  return next < 0 ? '' : lines.slice(next).join('\n').trimEnd()
}

/** The text of a cause for one row: `name` says what the test expected and what came instead, or what failed where the tool does not tell, and `about` the rest. */
export const causeParts = (message: string): { name: string; about: string } => {
  const [first = '', ...rest] = message
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  const failed = first.replace(EVERY_ERROR, '')
  const name = wish(rest)
  if (!name) return { name: failed, about: rest.join(' · ') }
  const others = rest.filter((l) => ![EXPECTED, RECEIVED, FOUND_NOTHING].some((said) => said.test(l)))
  return { name, about: [failed, ...others].join(' · ') }
}
