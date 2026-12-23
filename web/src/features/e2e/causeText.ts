const EVERY_ERROR = /^(?:Assertion|Timeout)?Error: (?:Timed out retrying after [^:]*: )?(?=\S)/
const EXPECTED = /^Expected(?: \w+)?: +(.*[^\s[{(])$/
const RECEIVED = /^Received(?: \w+)?: +(.*[^\s[{(])$/
const FOUND_NOTHING = /^Error: (.+)$/

const valueIn = (lines: string[], line: RegExp): string | undefined =>
  lines.map((l) => line.exec(l)?.[1]).find(Boolean)

const bothSides = (lines: string[]): string | undefined => {
  const expected = valueIn(lines, EXPECTED)
  const received = valueIn(lines, RECEIVED)
  const instead = received ? `received ${received}` : valueIn(lines, FOUND_NOTHING)
  return expected && instead ? `Expected ${expected}, ${instead}` : undefined
}

/** The text of a cause for one row: `name` says what the test expected and what came instead, or what failed where the tool does not tell both, and `about` the rest. */
export const causeParts = (message: string): { name: string; about: string } => {
  const [first = '', ...rest] = message
    .split('\n')
    .map((l) => l.trim())
    .filter(Boolean)
  const failed = first.replace(EVERY_ERROR, '')
  const sides = bothSides(rest)
  if (!sides) return { name: failed, about: rest.join(' · ') }
  const others = rest.filter((l) => ![EXPECTED, RECEIVED, FOUND_NOTHING].some((side) => side.test(l)))
  return { name: sides, about: [failed, ...others].join(' · ') }
}
