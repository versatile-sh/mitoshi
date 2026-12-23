import { useState } from 'react'
import { poll } from '../../api/api'
import { useConfig } from '../../app/config'
import { toProblem } from '../../lib/problem'
import { sessionOf } from '../../shell/session'
import { Button, CopyButton, Empty, Note } from '../../ui'
import { useLock } from '../settings/lock'
import { Notice } from '../settings/Notice'
import { useSettingAt } from '../settings/settingAnchor'
import { Fact, Setting } from '../settings/Setting'
import { Group, Sheet } from '../settings/Sheet'
import { useExtensionsQuery, useReloadExtensionsMutation } from './api'
import { ExtensionRow } from './ExtensionRow'
import type { ExtensionsDoc } from './types'
import { extensionAt } from './words'
import { WriteExtension } from './WriteExtension'
import './extensions.css'

const LOOK_MS = 5000

const Installed = ({ doc }: { doc: ExtensionsDoc }) => {
  const at = useSettingAt()
  const [open, setOpen] = useState<string | null>(at)
  const [shown, setShown] = useState(at)
  if (at !== shown) {
    setShown(at)
    if (at) setOpen(at)
  }
  const on = doc.extensions.filter((x) => x.state !== 'off').length
  return (
    <Group
      id="extensions"
      title="Installed"
      note={
        doc.extensions.length === 0
          ? undefined
          : `${on} of ${doc.extensions.length} on. ${
              doc.kept
                ? 'A switch stays as it is when the server starts again.'
                : 'A switch lasts until the server starts again, because it keeps nothing on disk.'
            }`
      }
    >
      {doc.problem ? (
        <div className="st-row">
          <Note icon="alert" tone="danger">
            {doc.problem}
          </Note>
        </div>
      ) : null}
      {doc.extensions.length === 0 ? (
        <div className="st-blank">
          <Empty title="No extension is installed">
            Put a folder with a file <code>extension.yaml</code> in the folder below. It shows here a few
            seconds later, and the server does not have to start again.
          </Empty>
        </div>
      ) : (
        doc.extensions.map((x) => (
          <ExtensionRow
            key={x.name}
            x={x}
            open={open === extensionAt(x.name)}
            onToggle={() => setOpen((was) => (was === extensionAt(x.name) ? null : extensionAt(x.name)))}
          />
        ))
      )}
    </Group>
  )
}

const Folder = ({ doc }: { doc: ExtensionsDoc }) => {
  const [reload, reloading] = useReloadExtensionsMutation()
  const problem = reloading.error ? toProblem(reloading.error) : null
  return (
    <Setting
      id="folder"
      label="Folder of the extensions"
      help={
        <span className="st-copy">
          <span className="mono">{doc.dir}</span>
          <CopyButton text={doc.dir} label={null} subject="the folder" />
        </span>
      }
      aside={
        problem ? (
          <span className="field-error" role="alert">
            {problem.detail || problem.title}
          </span>
        ) : (
          <span role="status">
            {!doc.exists
              ? 'It does not exist yet.'
              : reloading.isSuccess
                ? 'Read just now.'
                : 'The server looks at it every few seconds.'}
          </span>
        )
      }
    >
      <Button variant="secondary" icon="refresh" disabled={reloading.isLoading} onClick={() => void reload()}>
        {reloading.isLoading ? 'Reading' : 'Read it now'}
      </Button>
    </Setting>
  )
}

/** The section once its answer is here. */
export const ExtensionsBody = ({ doc, locked }: { doc: ExtensionsDoc; locked: string }) => (
  <Sheet tab="extensions" locked={locked}>
    <Installed doc={doc} />
    <Group title="This server">
      <Folder doc={doc} />
      <Fact id="programs" label="Extensions that run a program">
        {doc.programs ? (
          'Allowed.'
        ) : (
          <>
            Not allowed. The person who runs the server allows them with{' '}
            <span className="mono">extensions.programs: true</span>.
          </>
        )}
      </Fact>
      <Fact id="pinned" label="Which ones it reads">
        {doc.pinned_only
          ? 'Only the ones whose digest stands in the configuration file.'
          : 'Every folder that is put there.'}
      </Fact>
    </Group>
    <Group title="Your own">
      <WriteExtension templates={doc.templates} none={doc.extensions.length === 0} />
    </Group>
  </Sheet>
)

/** The extensions of this server: each with its switch, what it adds and what it did, and how to write one. */
export const ExtensionsTab = () => {
  const session = sessionOf(useConfig())
  const may = session.isAdmin || session.mode === 'local'
  const locked = useLock(may ? '' : 'Only an administrator of this server can switch an extension.')
  const { data, isError, error, refetch } = useExtensionsQuery(undefined, poll(LOOK_MS))
  if (!data)
    return isError ? (
      <Notice tab="extensions" error={error} onRetry={() => void refetch()} />
    ) : (
      <Notice tab="extensions" loading />
    )
  if (!data.enabled)
    return (
      <Notice
        tab="extensions"
        title="Extensions are off on this server"
        why={
          <>
            Set <code>extensions.enabled: true</code> in the configuration file and start the server again.
          </>
        }
      />
    )
  return <ExtensionsBody doc={data} locked={locked} />
}
