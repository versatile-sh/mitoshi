import { useState } from 'react'
import { Button } from '../../ui'
import './codeblock.css'

/** Preformatted snippet with a Copy button that announces its result. */
export const CodeBlock = ({ code, label }: { code: string; label: string }) => {
  const [copied, setCopied] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      setTimeout(() => setCopied(false), 1600)
    } catch {
      setCopied(false)
    }
  }
  return (
    <div className="codeblock">
      <pre className="codeblock-pre" tabIndex={0} aria-label={label}>
        <code>{code}</code>
      </pre>
      <Button
        className="codeblock-copy"
        icon={copied ? 'check' : 'copy'}
        onClick={() => void copy()}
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
