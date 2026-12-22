import { commonLead, stackName, stackOf } from './stacks'
import type { E2ETest, Framework } from './types'

type Placed = Pick<E2ETest, 'framework' | 'project' | 'spec'>

/** The quiet line under the name of a test: what it says of the test, and the whole of it for a tooltip. */
export type Places = { text: (t: Placed) => string; whole: (t: Placed) => string }

const isFile = (id: Framework): boolean => ['spec', 'file'].includes(stackOf(id).unit)

const line = (parts: readonly string[]): string => parts.filter(Boolean).join(' · ')

/** What tells the tests of a list apart: the tool when they are of several, what holds each test, without the start that all the packages or classes of a tool share, and its project. */
export const placesOf = (tools: readonly Framework[], tests: readonly Placed[]): Places => {
  const lead = new Map(
    tools
      .filter((id) => !isFile(id))
      .map((id) => [
        id,
        commonLead(id, [...new Set(tests.filter((t) => t.framework === id).map((t) => t.spec))]).length,
      ]),
  )
  const stack = (t: Placed): string => (tools.length > 1 ? stackName(t.framework) : '')
  return {
    text: (t) => line([stack(t), t.spec.slice(lead.get(t.framework) ?? 0), t.project]),
    whole: (t) => line([stack(t), t.spec, t.project]),
  }
}
