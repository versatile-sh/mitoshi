import { useState } from 'react'
import { Button, CodeBlock, Field, Input, Skeleton } from '../../ui'
import { FOLLOW_COMMAND } from '../onboarding/snippets'
import { useSettingsQuery } from './api'
import { Feedback } from './Feedback'
import { useSave, type Saver } from './useSave'
import './follow.css'

/** What the name of a repository looks like, shown where one is typed. */
export const REPO_EXAMPLE = 'owner/repo'

export type Follow = {
  name: string
  setName: (name: string) => void
  submit: () => void
  error: string | undefined
}

/** The name being typed, the request that follows it, and what the server says is wrong with it. */
export const useFollow = (saver: Saver): Follow => {
  const [name, setName] = useState('')
  const follow = async () => {
    if (await saver.save({ general: { repos: { add: [name.trim()] } } }))
      setName((now) => (now === name ? '' : now))
  }
  return {
    name,
    setName,
    submit: () => {
      if (name.trim()) void follow()
    },
    error: saver.errors['general.repos.add[0]'] ?? saver.errors['general.repos'],
  }
}

type FollowFormProps = { saver: Saver; editable: boolean }

/** Follows one more repository on the running server, with no restart: the server checks that the token can read it and keeps it in its configuration. */
export const FollowForm = ({ saver, editable }: FollowFormProps) => {
  const { name, setName, submit, error } = useFollow(saver)
  return (
    <form
      className="follow-form"
      onSubmit={(e) => {
        e.preventDefault()
        submit()
      }}
    >
      <Field label="Repository" error={error}>
        <Input
          mono
          value={name}
          placeholder={REPO_EXAMPLE}
          disabled={!editable}
          autoCapitalize="none"
          onChange={(e) => setName(e.target.value)}
        />
      </Field>
      <Button
        variant="primary"
        icon="plus"
        type="submit"
        busy={saver.saving}
        busyLabel="Checking"
        disabled={!editable || (!saver.saving && name.trim() === '')}
      >
        Follow
      </Button>
    </form>
  )
}

/** The follow form on its own, for a page that has no repository to show; a server whose list is fixed gets the command that names one instead. */
export const FollowHere = () => {
  const { data, isLoading } = useSettingsQuery()
  const saver = useSave()
  if (isLoading) return <Skeleton lines={2} />
  if (!data?.writable || !data.general.canFollow)
    return <CodeBlock code={FOLLOW_COMMAND} label="serve command" />
  return (
    <div className="follow-here">
      <FollowForm saver={saver} editable />
      <Feedback doc={data} saver={saver} />
    </div>
  )
}
