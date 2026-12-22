import type { ReactNode } from 'react'
import { Cell, ErrorState, Skeleton } from '../../ui'
import { useRawConfigQuery } from './api'
import { asRecord, type Json } from '../../model/read'

/** Loads the raw server configuration and renders skeleton or error states around `children`, in a panel of the size of the ones beside it. */
export const ConfigGate = ({ title, children }: { title: string; children: (config: Json) => ReactNode }) => {
  const { data, isLoading, isError, error, refetch } = useRawConfigQuery()
  if (isLoading)
    return (
      <Cell title={title} size="grow">
        <Skeleton lines={6} />
      </Cell>
    )
  if (isError)
    return (
      <Cell title={title} size="grow">
        <ErrorState error={error} onRetry={() => void refetch()} />
      </Cell>
    )
  return <>{children(asRecord(data))}</>
}
