import { currentTransport } from '../../api/api'
import { LinkButton } from '../../ui'

/** The list a CSV file holds: its API path, the same parameters the page asks with, and what the file has. */
export type CsvList = {
  path: string
  params: Record<string, string | number | undefined>
  name: string
}

/** Saves a list as a CSV file with every row, not only the ones the page shows. */
export const CsvButton = ({ path, params, name }: CsvList) => (
  <LinkButton
    href={currentTransport().url({ path, params: { ...params, format: 'csv' } })}
    icon="download"
    download
    label={`Save ${name} as CSV`}
  >
    CSV
  </LinkButton>
)
