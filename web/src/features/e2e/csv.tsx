import { currentTransport } from '../../api/api'
import { LinkButton } from '../../ui'

/** The list a CSV file holds: its API path, the same parameters the page asks with, and what the file has. */
export type CsvList = {
  path: string
  params: Record<string, string | number | undefined>
  name: string
}

const csvUrl = ({ path, params }: Pick<CsvList, 'path' | 'params'>): string =>
  currentTransport().url({ path, params: { ...params, format: 'csv' } })

/** Saves the file of a list from a menu, which has no link of its own to press. */
export const saveCsv = (list: Pick<CsvList, 'path' | 'params'>): void => {
  const link = document.createElement('a')
  link.href = csvUrl(list)
  link.download = ''
  document.body.append(link)
  link.click()
  link.remove()
}

/** Saves a list as a CSV file with every row, not only the ones the page shows. */
export const CsvButton = ({ path, params, name }: CsvList) => (
  <LinkButton href={csvUrl({ path, params })} icon="download" download label={`Save ${name} as CSV`}>
    CSV
  </LinkButton>
)
