import { useMemo, useState } from 'react'
import { useHighlighter } from '../../lib/highlight'
import { Empty, ErrorState, Picker, Skeleton } from '../../ui'
import { SyntaxText } from '../../ui/SyntaxText'
import { useE2eReplaySourceQuery, type ReplayKey } from './replayApi'
import { Rows } from './Rows'
import type { Place, Replay } from './types'
import { lackText } from './words'

const LONGEST = 2000

const Code = ({
  source,
  n,
  path,
  lines,
}: {
  source: ReplayKey
  n: number
  path: string
  lines: number[]
}) => {
  const { currentData, error, refetch } = useE2eReplaySourceQuery({ ...source, n })
  const highlighter = useHighlighter()
  const text = useMemo(() => (currentData ?? '').split('\n'), [currentData])
  if (error && currentData === undefined) return <ErrorState error={error} onRetry={() => void refetch()} />
  if (currentData === undefined)
    return (
      <div className="replay-pad">
        <Skeleton lines={8} />
      </div>
    )
  const lang = highlighter?.languageOf(path) ?? null
  const hits = new Set(lines)
  const digits = String(text.length).length
  return (
    <Rows
      label={`Source of ${path}`}
      items={text}
      picked={-1}
      seen={(lines[0] ?? 1) - 1}
      code
      rowClass={(_, i) =>
        ['replay-code', i + 1 === lines[0] ? 'is-hit' : hits.has(i + 1) ? 'is-way' : '']
          .filter(Boolean)
          .join(' ')
      }
    >
      {(line, i) => (
        <>
          <span className="replay-line-no" style={{ inlineSize: `${digits}ch` }}>
            {i + 1}
          </span>
          <span className="replay-code-text">
            {line.length > LONGEST ? (
              `${line.slice(0, LONGEST)}…`
            ) : (
              <SyntaxText text={line} lang={lang} highlighter={highlighter} />
            )}
          </span>
        </>
      )}
    </Rows>
  )
}

/** The code that ran a step, at its line, and the places that called it. */
export const SourceView = ({ replay, source, step }: { replay: Replay; source: ReplayKey; step: number }) => {
  const places = replay.steps[step - 1]?.source ?? []
  const [chosen, setChosen] = useState<{ step: number; at: number }>({ step, at: 0 })
  const at = chosen.step === step ? chosen.at : 0
  const place: Place | undefined = places[at]
  const file = place ? replay.files[place.file - 1] : undefined
  if (!place || !file)
    return (
      <Empty title="No source for this step">
        {replay.missing.includes('source')
          ? lackText('source', replay.tool)
          : 'The recording does not say which line ran it.'}
      </Empty>
    )
  const nameOf = (p: Place): string => `${replay.files[p.file - 1]?.path ?? ''}:${p.line}`
  return (
    <div className="replay-list">
      <div className="replay-tools">
        {places.length > 1 ? (
          <Picker
            label="Place in the source"
            trigger={<span className="clip mono">{nameOf(place)}</span>}
            triggerName={`Place in the source: ${nameOf(place)}`}
            value={String(at)}
            options={places.map((p, i) => ({
              value: String(i),
              text: nameOf(p),
              ...(i === 0 ? {} : { hint: 'called it' }),
            }))}
            onSelect={(v) => setChosen({ step, at: Number(v) })}
          />
        ) : (
          <span className="replay-text mono">{nameOf(place)}</span>
        )}
      </div>
      {file.held ? (
        <Code
          source={source}
          n={place.file}
          path={file.path}
          lines={[place.line, ...places.filter((p) => p.file === place.file).map((p) => p.line)]}
        />
      ) : (
        <Empty title="The text of this file is not here">{lackText('source', replay.tool)}</Empty>
      )}
    </div>
  )
}
