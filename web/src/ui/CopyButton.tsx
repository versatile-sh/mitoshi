import { useClipboard } from '../lib/clipboard'
import { Button, type ButtonVariant } from './Button'

export type CopyButtonProps = {
  text: string | (() => string)
  subject: string
  label?: string | null
  copiedLabel?: string
  variant?: ButtonVariant
  className?: string
  disabled?: boolean
}

/** Copies `text` and answers on the spot: the icon turns to a check, the label to `copiedLabel`, and a polite status names the `subject`; `label={null}` makes it an icon-only button. */
export const CopyButton = ({
  text,
  subject,
  label = 'Copy',
  copiedLabel = 'Copied',
  variant = 'ghost',
  className,
  disabled = false,
}: CopyButtonProps) => {
  const [copied, copy] = useClipboard()
  const icon = copied ? 'check' : 'copy'
  const onClick = () => void copy(typeof text === 'function' ? text() : text)
  const classes = { ...(className ? { className } : {}), disabled }
  return (
    <>
      {label === null ? (
        <Button
          variant={variant}
          icon={icon}
          aria-label={copied ? `${subject} copied` : `Copy ${subject}`}
          onClick={onClick}
          {...classes}
        />
      ) : (
        <Button variant={variant} icon={icon} aria-label={`Copy ${subject}`} onClick={onClick} {...classes}>
          {copied ? copiedLabel : label}
        </Button>
      )}
      <span className="visually-hidden" role="status" aria-live="polite">
        {copied ? `${subject} copied` : ''}
      </span>
    </>
  )
}
