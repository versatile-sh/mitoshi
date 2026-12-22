import { codeParts } from './codeParts'

/** A sentence with what stands between backticks set as code. */
export const Said = ({ text }: { text: string }) => (
  <>
    {codeParts(text).map((p, i) =>
      p.code ? (
        <code key={i} className="mono">
          {p.text}
        </code>
      ) : (
        p.text
      ),
    )}
  </>
)
