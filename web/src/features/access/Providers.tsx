import { Button, CopyButton } from '../../ui'
import { openHelp } from '../help/helpStore'
import { Fact } from '../settings/Setting'
import { Group } from '../settings/Sheet'
import type { ProviderRow } from './types'

/** The ways to sign in to this server; they stand in its configuration, and no secret of theirs is ever sent here. */
export const Providers = ({ providers }: { providers: ProviderRow[] }) => (
  <Group
    id="providers"
    title="Ways to sign in"
    note={
      <>
        They stand in the configuration file, under <span className="mono">auth.providers</span>.
      </>
    }
  >
    {providers.length === 0 ? (
      <p className="st-row muted">
        <span>
          None, so nobody can sign in.{' '}
          <Button
            variant="ghost"
            className="st-back"
            onClick={() => openHelp({ view: 'guide', guide: '07-auth-and-access' })}
          >
            Read how to add one
          </Button>
        </span>
      </p>
    ) : (
      providers.map((p) => (
        <Fact
          key={p.id}
          label={p.name}
          help={
            <>
              Called <span className="mono">{p.id}</span> in the configuration
            </>
          }
          note="The page that starts this sign-in."
        >
          <span className="st-copy">
            <span className="mono">{p.url}</span>
            <CopyButton
              text={new URL(p.url, location.href).href}
              label={null}
              subject={`the address of ${p.name}`}
            />
          </span>
        </Fact>
      ))
    )}
  </Group>
)
