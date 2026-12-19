import { ToolResult, normalizeResult } from '../../genui'
import { toProblem } from '../../lib/problem'
import { Button, Note, Skeleton } from '../../ui'
import { useAssistantRefQuery } from './api'
import { toolErrorText } from './errors'
import type { ToolOutcome } from './protocol'
import { adaptRef } from './ref'
import { omittedNote, resultKind } from './steps'

const Rendered = ({ tool, named, data }: { tool: string; named: string | null; data: unknown }) => {
  const kind = resultKind(tool, named) ?? tool
  return <ToolResult kind={kind} data={normalizeResult(kind, data)} />
}

const RefResult = ({ tool, path, query }: { tool: string; path: string; query: Record<string, string> }) => {
  const { data, isFetching, isError, error, refetch } = useAssistantRefQuery({ path, query })
  if (isError)
    return (
      <div className="as-note-row">
        <Note icon="alert">{toProblem(error).title}</Note>
        <Button variant="ghost" icon="refresh" onClick={() => void refetch()}>
          Try again
        </Button>
      </div>
    )
  if (isFetching || data === undefined) return <Skeleton lines={3} />
  const adapted = adaptRef(tool, data, query)
  return adapted === null ? (
    <ToolResult kind={tool} data={data} />
  ) : (
    <ToolResult kind={adapted.kind} data={normalizeResult(adapted.kind, adapted.data)} />
  )
}

export type ToolOutcomeViewProps = { tool: string; outcome: ToolOutcome | null; live: boolean }

/** One tool result in the panel: rendered by its kind, fetched when it came as a reference, or a plain line when there is nothing to show. */
export const ToolOutcomeView = ({ tool, outcome, live }: ToolOutcomeViewProps) => {
  if (outcome === null)
    return live ? <Skeleton lines={2} /> : <Note icon="info">This step has no recorded result.</Note>
  switch (outcome.status) {
    case 'data':
      return <Rendered tool={tool} named={outcome.kind} data={outcome.data} />
    case 'ref':
      return <RefResult tool={tool} path={outcome.path} query={outcome.query} />
    case 'omitted':
      return <Note icon="info">{omittedNote(tool)}</Note>
    case 'error':
      return <Note icon="alert">{toolErrorText(outcome.code)}</Note>
    default:
      return (
        <Note icon="info">
          A saved conversation keeps the tool input, not its result. Ask again to see it.
        </Note>
      )
  }
}
