import { commonLead, stackName, unitHead } from './stacks'
import type { E2ETest, Framework } from './types'

type Placed = Pick<E2ETest, 'framework' | 'project' | 'spec'>

/** The quiet column of a list of tests: its heading, what it says of a test and the whole of it for a tooltip. */
export type Places = {
  head: string
  wide: boolean
  text: (t: Placed) => string
  whole: (t: Placed) => string
}

const joined = (t: Placed): string => [stackName(t.framework), t.project].filter(Boolean).join(' · ')

/** What tells the tests of a list apart: the tool when they are of several, the project when one has any, else what holds each test, without the start that all of them share. */
export const placesOf = (tools: readonly Framework[], tests: readonly Placed[]): Places => {
  const [tool] = tools
  if (tools.length > 1 || tool === undefined)
    return { head: 'Stack', wide: true, text: joined, whole: (t) => `${joined(t)} · ${t.spec}` }
  if (tests.some((t) => t.project))
    return { head: 'Project', wide: false, text: (t) => t.project, whole: (t) => t.project }
  const lead = commonLead(tool, [...new Set(tests.map((t) => t.spec))])
  return { head: unitHead([tool]), wide: true, text: (t) => t.spec.slice(lead.length), whole: (t) => t.spec }
}
