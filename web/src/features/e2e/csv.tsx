import { currentTransport } from '../../api/api'

/** The list a CSV file holds: its API path, the same parameters the page asks with, and what the file has. */
export type CsvList = {
  path: string
  params: Record<string, string | number | undefined>
  name: string
}

/** The address of the CSV file of a list, which has every row and not only the ones the page shows. */
export const csvUrl = ({ path, params }: Pick<CsvList, 'path' | 'params'>): string =>
  currentTransport().url({ path, params: { ...params, format: 'csv' } })

/** Saves the file of an address from a menu, which has no link of its own to press. */
export const saveFile = (href: string, name = ''): void => {
  const link = document.createElement('a')
  link.href = href
  link.download = name
  document.body.append(link)
  link.click()
  link.remove()
}

export const saveCsv = (list: Pick<CsvList, 'path' | 'params'>): void => saveFile(csvUrl(list))
