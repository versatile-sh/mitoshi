import { useState } from 'react'
import { useAskedAgain } from '../api/quiet'
import { isLate, toProblem } from '../lib/problem'
import { readAs } from '../lib/reads'
import { Button, type ButtonVariant } from './Button'

export type RetryButtonProps = { error: unknown; onRetry: () => void; variant?: ButtonVariant }

/** Asks again for what ended in `error`: anew from GitHub, or, where the answer was only late, for the rest of it. It is busy after a press, never while the page asks by itself. */
export const RetryButton = ({ error, onRetry, variant = 'secondary' }: RetryButtonProps) => {
  const [pressed, setPressed] = useState<{ error: unknown } | null>(null)
  const onItsWay = useAskedAgain(error)
  const busy = onItsWay && pressed?.error === error
  const ask = (): void => {
    if (busy) return
    setPressed({ error })
    readAs(isLate(toProblem(error)) ? null : 'fresh', onRetry)
  }
  return (
    <Button
      variant={variant}
      icon="refresh"
      className={busy ? 'is-spinning' : undefined}
      aria-busy={busy || undefined}
      aria-disabled={busy || undefined}
      onClick={ask}
    >
      Try again
    </Button>
  )
}
