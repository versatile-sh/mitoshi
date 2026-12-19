import { CopyButton } from '../../ui'
import './codeblock.css'

/** Preformatted snippet with a Copy button that announces its result. */
export const CodeBlock = ({ code, label }: { code: string; label: string }) => (
  <div className="codeblock">
    <pre className="codeblock-pre" tabIndex={0} aria-label={label}>
      <code>{code}</code>
    </pre>
    <CopyButton className="codeblock-copy" variant="secondary" text={code} subject={label} />
  </div>
)
