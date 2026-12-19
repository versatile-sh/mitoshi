import { useClipboard } from '../../lib/clipboard'
import { Button } from '../../ui'
import './codeblock.css'

/** Preformatted snippet with a Copy button that announces its result. */
export const CodeBlock = ({ code, label }: { code: string; label: string }) => {
  const [copied, copy] = useClipboard()
  return (
    <div className="codeblock">
      <pre className="codeblock-pre" tabIndex={0} aria-label={label}>
        <code>{code}</code>
      </pre>
      <Button
        className="codeblock-copy"
        icon={copied ? 'check' : 'copy'}
        onClick={() => void copy(code)}
        aria-label={`Copy ${label}`}
      >
        {copied ? 'Copied' : 'Copy'}
      </Button>
      <span className="visually-hidden" role="status" aria-live="polite">
        {copied ? `${label} copied` : ''}
      </span>
    </div>
  )
}
