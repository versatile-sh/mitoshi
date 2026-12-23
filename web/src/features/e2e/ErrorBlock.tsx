import { useState, type ReactNode } from 'react'
import { parseAnsi } from '../../lib/ansi'
import { plural } from '../../lib/format'
import { useHighlighter } from '../../lib/highlight'
import { Button, CopyButton, Icon } from '../../ui'
import { SyntaxText } from '../../ui/SyntaxText'
import { errorParts } from './errorText'
import { TermText } from './parts'
import type { E2EError } from './types'

const LONG = 60
const BRIEF = 30

/** Shows a text whole; one of more than 60 lines starts with its first 30, and `toggle` is the button for the rest. */
const useLong = (text: string): { shown: string; toggle: ReactNode } => {
  const [all, setAll] = useState(false)
  const lines = text.split('\n')
  if (lines.length <= LONG) return { shown: text, toggle: null }
  return {
    shown: all ? text : lines.slice(0, BRIEF).join('\n'),
    toggle: (
      <Button variant="secondary" className="e2e-long" aria-expanded={all} onClick={() => setAll(!all)}>
        {all ? 'Show less' : `Show all ${plural(lines.length, 'line')}`}
      </Button>
    ),
  }
}

const Snippet = ({ error }: { error: E2EError }) => {
  const highlighter = useHighlighter()
  const lang = highlighter?.languageOf(error.file) ?? null
  const lines = parseAnsi(error.snippet)
    .map((r) => r.text)
    .join('')
    .split('\n')
  return (
    <pre className="e2e-frame mono" tabIndex={0} aria-label={`Code around ${error.file}:${error.line}`}>
      {lines.map((line, i) => (
        <span
          key={i}
          className={line.trimStart().startsWith('>') ? 'e2e-frame-line is-hit' : 'e2e-frame-line'}
        >
          <SyntaxText text={line} lang={lang} highlighter={highlighter} />
          {'\n'}
        </span>
      ))}
    </pre>
  )
}

const Message = ({ text }: { text: string }) => {
  const { shown, toggle } = useLong(text)
  return (
    <>
      <p className="e2e-message mono">
        <TermText>{shown}</TermText>
      </p>
      {toggle}
    </>
  )
}

const Stack = ({ text }: { text: string }) => {
  const { shown, toggle } = useLong(text)
  return (
    <details className="e2e-stack">
      <summary>
        <Icon name="chevron" size={14} /> Stack trace
      </summary>
      <pre className="mono" tabIndex={0} aria-label="Stack trace">
        <TermText>{shown}</TermText>
      </pre>
      {toggle}
    </details>
  )
}

/** One error of an attempt: where it was thrown, its message, the code around it and the stack behind a disclosure. */
export const ErrorBlock = ({ error }: { error: E2EError }) => {
  const { message, stack, place } = errorParts(error)
  return (
    <article className="e2e-error">
      <div className="e2e-error-head">
        <span className="mono muted clip">{place || 'Error'}</span>
        <CopyButton text={[message, error.snippet, stack].filter(Boolean).join('\n\n')} subject="error" />
      </div>
      <Message text={message} />
      {error.snippet ? <Snippet error={error} /> : null}
      {stack ? <Stack text={stack} /> : null}
    </article>
  )
}
