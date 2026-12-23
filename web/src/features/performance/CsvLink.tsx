import { useConfig } from '../../app/config'
import { LinkButton, Tooltip } from '../../ui'

/** The link that saves a table as CSV. The sample data holds the whole first table of a page only, so a `part` of it, or a second table, has no link there. */
export const CsvLink = ({ to, part = false }: { to: string; part?: boolean }) => {
  const sample = useConfig().mode === 'demo'
  return sample && part ? null : (
    <Tooltip title="Save as CSV" placement="below" align="end" whenCut>
      {(bind) => (
        <LinkButton {...bind} href={to} icon="download" download>
          CSV
        </LinkButton>
      )}
    </Tooltip>
  )
}
