import { useAppDispatch, useAppSelector } from '../../app/hooks'
import { dismissWelcome } from '../../app/uiSlice'
import { Button, Cell } from '../../ui'
import { CodeBlock } from '../local/CodeBlock'
import './welcome.css'

const sampler = `permissions:
  contents: read
  actions: read

steps:
  - uses: versatile-sh/versatile-actions/action@main
    with:
      setup-go: "true"
  - run: go test -json ./... | tee test.json
  - uses: versatile-sh/versatile-actions/action@main
    if: always()
    with:
      command: stop`

const sso = `{
  "identity": {
    "provider": "oidc",
    "issuer": "https://idp.example.com/realms/acme",
    "client_id": "versatile-actions",
    "client_secret_env": "VA_IDP_SECRET"
  },
  "policy_file": "/etc/versatile-actions/policy.json"
}`

/** First visit guide with three steps; hidden for good once dismissed. */
export const WelcomeHint = () => {
  const dismissed = useAppSelector((s) => s.ui.welcomeDismissed)
  const dispatch = useAppDispatch()
  if (dismissed) return null
  return (
    <Cell
      id="welcome"
      title="Get the most out of Mitoshi"
      info="Three steps. Dismiss this guide once you are set; it does not come back."
      actions={
        <Button
          variant="ghost"
          icon="x"
          aria-label="Dismiss the welcome guide"
          onClick={() => dispatch(dismissWelcome())}
        />
      }
    >
      <ol className="wl-steps">
        <li className="wl-step">
          <h3 className="wl-h">See every run live</h3>
          <p className="wl-text">
            Mitoshi shows each run, job and step of your GitHub Actions workflows with its share of the job,
            where the runner saturated, how well shards are balanced and whether a step got better or worse
            against its history.
          </p>
        </li>
        <li className="wl-step">
          <h3 className="wl-h">Add the sampler to a workflow</h3>
          <p className="wl-text">
            The sampler step adds CPU, memory and disk per step. Start it at the top of the job and stop it at
            the bottom. It costs under 1% of one core and never fails the job.
          </p>
          <CodeBlock code={sampler} label="sampler workflow steps" />
        </li>
        <li className="wl-step">
          <h3 className="wl-h">Connect SSO for your team</h3>
          <p className="wl-text">
            In team mode, <code>versatile-actions server --config config.json</code> signs people in through
            your identity provider and applies a policy file. See <code>docs/AUTHZ.md</code> for the policy
            and the sign-in flow.
          </p>
          <CodeBlock code={sso} label="team server SSO configuration" />
        </li>
      </ol>
    </Cell>
  )
}
