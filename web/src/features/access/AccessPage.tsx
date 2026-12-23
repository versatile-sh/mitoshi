import { useState } from 'react'
import { replacePlace } from '../../app/address'
import { isNotFound, toProblem } from '../../lib/problem'
import { draftStore } from '../settings/drafts'
import { useLock } from '../settings/lock'
import { Notice } from '../settings/Notice'
import { SaveBar } from '../settings/SaveBar'
import { settingHref } from '../settings/settingIndex'
import { Group, Sheet } from '../settings/Sheet'
import { AllTokens } from '../tokens/AllTokens'
import { ServiceAccounts } from '../tokens/ServiceAccounts'
import { useAccessQuery, useSaveBindingsMutation } from './api'
import { CheckPerson } from './CheckPerson'
import { Erase } from './Erase'
import {
  isEdited,
  isUnfinished,
  lineProblem,
  linesOf,
  noEdits,
  savedAs,
  savedText,
  type LinesDraft,
} from './lines'
import { Lines } from './Lines'
import { People } from './People'
import { Providers } from './Providers'
import type { Access, BindingRow } from './types'
import './access.css'

const drafts = draftStore<LinesDraft>(noEdits)

type Saver = {
  saving: boolean
  /** What the last save did; empty before the first one. */
  saved: string
  problem: string
  save: (rows: BindingRow[], version: number, added: number) => void
}

/** The section once its answer is here. */
export const AccessBody = ({ access, saver }: { access: Access; saver: Saver }) => {
  const draft = drafts.use()
  const lines = linesOf(access.bindings, draft)
  const unfinished = lines.filter(isUnfinished).length
  const wrong = lines.filter((l) => !isUnfinished(l) && lineProblem(l.now, access) !== null).length
  return (
    <Sheet
      tab="access"
      locked={useLock()}
      foot={
        access.editable ? (
          <SaveBar
            changes={lines.filter(isEdited).length}
            wrong={wrong}
            missing={unfinished > 0 ? 'Fill in the new line to save it' : ''}
            saving={saver.saving}
            problem={saver.problem}
            saved={saver.saved}
            {...(access.persistent ? {} : { rest: 'Kept in memory: lost when the server restarts' })}
            onSave={() => saver.save(savedAs(lines), access.version, draft.added.length)}
            onDiscard={drafts.clear}
          />
        ) : undefined
      }
    >
      <People users={access.users} providers={access.providers} />
      <Lines access={access} lines={lines} draft={draft} onChange={(next) => drafts.edit(() => next)} />
      <Group title="Try it">
        <CheckPerson providers={access.providers} />
      </Group>
      <ServiceAccounts />
      <AllTokens />
      <Providers providers={access.providers} />
      <Erase />
    </Sheet>
  )
}

const CLASH = /changed by someone else/

/** Who is signed in, who gets which role, the accounts and tokens of machines, the ways to sign in, and erasing. */
export const AccessPage = () => {
  const { data, isLoading, isError, error, refetch } = useAccessQuery()
  const [save, state] = useSaveBindingsMutation()
  const [sent, setSent] = useState({ total: 0, added: 0 })
  if (isLoading) return <Notice tab="access" loading />
  if (isError && isNotFound(error))
    return (
      <Notice
        tab="access"
        title="Only an administrator can open this"
        why="Ask an administrator of this server for the admin role, or for the change you need."
      />
    )
  if (isError || !data) return <Notice tab="access" error={error} onRetry={() => void refetch()} />
  const problem = state.error ? toProblem(state.error) : null
  const clash = problem !== null && CLASH.test(problem.detail)
  return (
    <AccessBody
      access={data}
      saver={{
        saving: state.isLoading,
        saved: state.isSuccess ? savedText(sent.total, sent.added) : '',
        problem: clash
          ? 'Somebody else changed the lines, and these are the new ones. Yours are kept: look at them and save again.'
          : problem
            ? problem.detail || problem.title
            : '',
        save: (rows, version, added) => {
          setSent({ total: rows.length, added })
          void save({ rows, version }).then((res) => {
            if ('error' in res) {
              if (CLASH.test(toProblem(res.error).detail)) void refetch()
              return
            }
            drafts.clear()
            if (added > 0) replacePlace(settingHref({ tab: 'access', id: `line-${rows.length - added + 1}` }))
          })
        },
      }}
    />
  )
}
