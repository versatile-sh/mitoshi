import { CopyButton } from './CopyButton'
import './codeblock.css'

export type CodeBlockProps = {
  code: string
  label: string
}

/** Preformatted snippet on the one code surface; Copy sits beside the code, centred for one line and at the top for several, and the code scrolls inside its own area. */
export const CodeBlock = ({ code, label }: CodeBlockProps) => (
  <div className="codeblock" data-lines={code.includes('\n') ? 'multi' : 'single'}>
    <pre className="codeblock-pre" tabIndex={0} aria-label={label}>
      <code>{code}</code>
    </pre>
    <CopyButton className="codeblock-copy" variant="secondary" text={code} subject={label} />
  </div>
)
