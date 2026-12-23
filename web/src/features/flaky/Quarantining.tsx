import { useState } from 'react'
import { createPortal } from 'react-dom'
import { useConfig } from '../../app/config'
import { pageTime } from '../../lib/now'
import { Button, Dialog, DialogActions, ErrorState, SelectField, TextField, Tip } from '../../ui'
import { useQuarantineMutation, useUnquarantineMutation, type QuarantineArg } from './api'
import { endOf, termText, terms, type Term } from './quarantine'
import type { Quarantine } from './types'
import './flaky.css'

type Quarantining = { allowed: true } | { allowed: false; reason: string }

/** Whether this reader may set a test aside, and why not. */
export const useQuarantining = (): Quarantining => {
  const config = useConfig()
  if (config.mode === 'local' || (config.mode === 'server' && (config.roles ?? []).includes('admin')))
    return { allowed: true }
  return {
    allowed: false,
    reason:
      config.mode === 'server'
        ? 'Only an admin of this workspace can quarantine or lift a test.'
        : 'Quarantine is not available in the demo.',
  }
}

/** What this reader may do with the quarantine of a test: lift the one it has at once, or be asked about a new one. */
export const useAside = (repo: string, held: Quarantine | null | undefined) => {
  const may = useQuarantining()
  const [lift, { isLoading }] = useUnquarantineMutation()
  const aside = held && !held.expired ? held : null
  return {
    aside,
    reason: may.allowed ? null : may.reason,
    off: !may.allowed || isLoading,
    act: (ask: () => void): void => {
      if (aside) void lift({ repo, suite: aside.suite, name: aside.name })
      else ask()
    },
  }
}

/** A test as its reports name it. */
export type QuarantineTarget = Omit<QuarantineArg, 'reason' | 'until'>

const isTerm = (value: string): value is Term => terms.some((t) => t === value)

/** Asks why a test is set aside and until when, and does it. */
export const QuarantineDialog = ({ target, onClose }: { target: QuarantineTarget; onClose: () => void }) => {
  const [now] = useState(pageTime)
  const [reason, setReason] = useState('')
  const [term, setTerm] = useState<Term>('30')
  const [quarantine, { isLoading, isError, error }] = useQuarantineMutation()
  return createPortal(
    <Dialog open onClose={onClose} title="Quarantine this test">
      <form
        className="fk-form"
        onSubmit={(e) => {
          e.preventDefault()
          void quarantine({
            ...target,
            until: endOf(term, now),
            ...(reason.trim() ? { reason: reason.trim() } : {}),
          })
            .unwrap()
            .then(onClose, () => undefined)
        }}
      >
        <p>
          A failure of <span className="mono">{target.name}</span> in{' '}
          <span className="mono">{target.repo}</span> will be shown and count for nothing: no verdict, commit
          status or alert turns red for it. Your name is kept with it.
        </p>
        <TextField
          label="Reason"
          value={reason}
          onChange={setReason}
          maxLength={500}
          placeholder="Issue or ticket that tracks the fix"
        />
        <SelectField
          label="Until"
          value={term}
          options={terms.map((t) => ({ value: t, label: termText(t, now) }))}
          onChange={(v) => {
            if (isTerm(v)) setTerm(v)
          }}
        />
        {isError ? <ErrorState error={error} /> : null}
        <DialogActions>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="primary" type="submit" disabled={isLoading}>
            Quarantine
          </Button>
        </DialogActions>
      </form>
    </Dialog>,
    document.body,
  )
}

/** Sets a test aside or lifts its quarantine, for a reader who may; one whose quarantine ended can be set aside again. */
export const QuarantineButton = ({
  target,
  held,
}: {
  target: QuarantineTarget
  held: Quarantine | null | undefined
}) => {
  const { aside, reason, off, act } = useAside(target.repo, held)
  const [open, setOpen] = useState(false)
  const button = (
    <Button variant="ghost" disabled={off} onClick={() => act(() => setOpen(true))}>
      {aside ? 'Lift quarantine' : 'Quarantine'}
    </Button>
  )
  return (
    <>
      {reason ? <Tip tip={reason}>{button}</Tip> : button}
      {open ? <QuarantineDialog target={target} onClose={() => setOpen(false)} /> : null}
    </>
  )
}
