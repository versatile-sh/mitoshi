import { Suspense } from 'react'
import { CopyButton, Empty, ErrorState, Skeleton } from '../ui'
import { kindOfTool, resolveResult } from './registry'

export type ToolState = 'pending' | 'done' | 'error'

export type ToolResultProps = { kind: string; data?: unknown; state?: ToolState; error?: unknown }

const preview = (data: unknown): string => {
  try {
    return JSON.stringify(data, null, 2)?.slice(0, 4000) ?? ''
  } catch {
    return ''
  }
}

const Fallback = ({ title, kind, data }: { title: string; kind: string; data: unknown }) => (
  <Empty title={title}>
    <span className="mono">{kind}</span>
    <pre className="genui-raw mono">{preview(data)}</pre>
    <CopyButton text={() => preview(data)} subject="result" />
  </Empty>
)

/** Renders one tool result with a registered component, a skeleton while pending, or a safe fallback. */
export const ToolResult = ({ kind, data, state = 'done', error }: ToolResultProps) => {
  if (state === 'pending') return <Skeleton />
  if (state === 'error') return <ErrorState error={error ?? new Error('The tool failed')} />
  const out = resolveResult(kind, data)
  if (out.status === 'ok') return <Suspense fallback={<Skeleton />}>{out.node}</Suspense>
  return (
    <Fallback
      title={out.status === 'unknown-kind' ? 'Unsupported result' : 'Result does not match its kind'}
      kind={kind}
      data={data}
    />
  )
}

export type ToolPart = {
  tool: string
  state: 'input-streaming' | 'input-available' | 'output-available' | 'output-error'
  output?: unknown
  errorText?: string
}

/** Renders a tool part of a streamed message by mapping its tool name to a result kind. */
export const ToolPartResult = ({ part }: { part: ToolPart }) => {
  const kind = kindOfTool(part.tool)
  const state: ToolState =
    part.state === 'output-available' ? 'done' : part.state === 'output-error' ? 'error' : 'pending'
  if (kind === null && state === 'done')
    return <Fallback title="Unsupported result" kind={part.tool} data={part.output} />
  return (
    <ToolResult
      kind={kind ?? part.tool}
      data={part.output}
      state={state}
      {...(part.errorText === undefined ? {} : { error: new Error(part.errorText) })}
    />
  )
}
