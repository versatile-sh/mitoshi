import type { Highlighter, Language } from '../lib/highlight'
import './syntax.css'

export type SyntaxTextProps = { text: string; lang: Language | null; highlighter: Highlighter | null }

/** One line of source with its tokens as colored spans; without a language or a loaded highlighter it is the plain text. Tokens are React text nodes, so source can never become markup. */
export const SyntaxText = ({ text, lang, highlighter }: SyntaxTextProps) => {
  if (!highlighter || !lang) return <>{text}</>
  return (
    <>
      {highlighter.tokenize(lang, text).map((t, i) =>
        t.kind ? (
          <span key={i} className={`syn syn-${t.kind}`}>
            {t.text}
          </span>
        ) : (
          t.text
        ),
      )}
    </>
  )
}
