# Quick start (team)

People sign in with their GitHub account, and each one sees only the repositories that this account can read in your organization.

For one person on one machine, use the [local quick start](02-quick-start-local.md).

## The short way: simple mode

You need a machine with a public HTTPS address, the right to install an App in your GitHub organization, and the program, which you build as in the [local quick start](02-quick-start-local.md#1-install-it). Then it is two lines of configuration, one command and one sign-in.

Save the two lines as `server.yaml`, with your own address and organization in the place of the examples:

```yaml
public_url: https://mitoshi.acme.com
org: acme
```

Start the setup:

```sh
mitoshi server --config server.yaml --setup
```

1. The terminal prints an address. It works once, for one hour, and nobody can guess it. Open it.
2. Choose your organization, or your own user, as the owner of a new GitHub App, and approve it on GitHub. The App is what the server reads GitHub with. It asks for six rights, all of them read only. **What each right is for**, under them on the page, opens [the table that says it](06-team-server.md#the-rights-of-the-app). GitHub hands its keys straight to the server, so there is nothing to copy.
3. Install the App in the organization. The page has the link.
4. Start the server again, now without `--setup`.

That is all. Open your address and sign in with GitHub.

### Good to know

- **The keys** are in `secrets/` beside the file (`setup.secrets_dir` moves it). Only the user that runs the server can read them (folder `0700`, files `0600`), and they never stand in a log. `server.yaml` only gets the paths to them and what is no secret.
- **The history** is kept in memory and is gone after a restart. To keep it, add `store` to the file, with the `postgres://` address of a database, or with `file:` and a folder.
- **The address.** The server listens on `127.0.0.1:8080`, so put a proxy with TLS in front of it. It can also serve HTTPS by itself, with `listen`, `tls_cert` and `tls_key` ([team server guide](06-team-server.md#config-file)).
- **The setup starts by itself** when the file has no `github.app_id` and no `github.client_id`, also without `--setup`.

### Who may see and do what

| Key | Default | Meaning |
|---|---|---|
| `org` | none | One organization or a list. It is short for `repos: ["acme/*"]` and `discover.orgs: ["acme"]` |
| `access.default_role` | `viewer` | What everybody who signs in may do. A `viewer` looks at runs, measurements and analyses, a `maintainer` may also export, use the assistant and act on GitHub once you turn that on, and `none` keeps everybody out except `access.admins` |
| `access.admins` | none | The GitHub logins that get `admin`: Settings, Access and the audit log |

A role never opens more than GitHub does. Who cannot read a repository on GitHub gets `404` for it here too. When a person sees nothing, the page says why, and `GET /api/config` gives the reason in `empty_reason` ([contract](../CONTRACT.md)).

To ask why one person can or cannot read one repository:

```sh
mitoshi access explain --config server.yaml --user alice --repo acme/web
```

It prints the answer and the rule that decided. With a GitHub App it also asks GitHub what this person may do in the repository. Without one it says that it did not check that.

Your company signs in with Okta, Keycloak, Microsoft Entra ID or Google? Roles then come from your groups: see [auth and access](07-auth-and-access.md).

## Add CPU and memory

This part is optional, and it works however you installed the server. The sampler is a small program that runs inside a job and measures what each step uses. Start it at the top of the job and stop it at the end:

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      setup-go: "true"
      relay: otlp
      endpoint: https://mitoshi.acme.com
  # the steps of your job
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
```

`relay` is the way the measurements leave the job, and `otlp` sends them straight to your server. The job proves who it is with a token that GitHub makes for this one run (OIDC), so no password stands in the workflow. Its input `audience` must be the same as `oidc.audience` of the server; both are `mitoshi` when you change nothing. More in [the sampler](04-sampler-action.md).

## For Docker Compose, or an App registered by hand

You need this part only when the server and its Postgres have to run in Docker Compose, or when the rules of your company ask that a person registers the GitHub App and keeps its keys. Everybody else is done above. For systemd, Helm or Render, see [Deploy Mitoshi](../DEPLOY.md); every key of the file is in the [team server guide](06-team-server.md).

You need:

- A machine with Docker Compose and a public HTTPS address. The Compose file listens on `127.0.0.1` only, so put a proxy with TLS in front.
- The rights of an owner in the GitHub organization, to create and install an App.
- A copy of this repository, or of its folder `deploy/`.

### 1. Register the GitHub App

`deploy/github-app/manifest.json` is the manifest of the App: the file that tells GitHub its name, its addresses and what it may do. It asks for [six rights](06-team-server.md#the-rights-of-the-app), all of them read only. Copy it, put your own address in the place of the examples, and create the App from it on GitHub. Then:

1. Generate a private key and keep it as `github-app.pem`.
2. Set the webhook URL to `https://mitoshi.acme.com/api/webhook`, with a long random secret. A webhook is the message that GitHub sends to the server when a run starts, moves on or ends.
3. Install the App in the organization and write down the installation id.

Details: [Registering the GitHub App](../DEPLOY.md#registering-the-github-app).

### 2. Fill in the configuration

```sh
cd deploy/compose
cp .env.example .env
```

The secrets go in `.env`: `POSTGRES_PASSWORD`, `MITOSHI_WEBHOOK_SECRET`, `MITOSHI_CLIENT_SECRET` and `MITOSHI_SESSION_KEY` (at least 32 random bytes, for example from `openssl rand -hex 32`). They never go in `server.json`, which only names the variables.

In `server.json`, set `public_url`, `github.client_id` and `repos`, the repositories or owners that the server may follow. To read GitHub with the App, add `app_id`, `installation_id` and `"private_key_file": "/run/secrets/github-app.pem"` under `github`. Then let the user of the container (uid 65532) read the key, and start:

```sh
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

Without the key of an App, `docker compose up -d` starts the server with the example values only.

### 3. Check it

```sh
curl -fsS https://mitoshi.acme.com/healthz
curl -fsS https://mitoshi.acme.com/readyz
```

`/healthz` says that the server is alive and never touches the database. `/readyz` asks Postgres too. Changes to the database are made when the server starts.

### 4. Sign in and look

Open `https://mitoshi.acme.com`. With GitHub sign-in, each person sees the repositories their own account can read, out of those in `repos` ([repository discovery](06-team-server.md#repository-discovery)). Roles and rules come on top: [auth and access](07-auth-and-access.md).

Then open **Settings, Connections, Integrations**. It says for each repository how it is read and when the last event came. "GitHub sends its events" means that the App and its secret are right; see [data sources](22-data-sources.md).

## Next

- Use a managed database and more servers: [Deploy Mitoshi](../DEPLOY.md).
- Set up single sign-on and roles: [auth and access](07-auth-and-access.md).
- See what is stored and for how long: [security model](../SECURITY-MODEL.md) and [audit and governance](../GOVERNANCE.md).
