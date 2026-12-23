# Identity providers, one by one

The exact fields for each provider. What the settings mean is in [AUTH.md](AUTH.md#providers). No provider is required: `mitoshi serve` has no sign-in, and a team server works with [GitHub](#github) alone.

After you change something, run the check. It signs nobody in, and it says what to fix:

```text
$ mitoshi auth check --config server.yaml
Okta (okta) https://acme.okta.com
  ok       secret     read from the variable MITOSHI_OKTA_SECRET
  ok       discovery  it answers, and calls itself https://acme.okta.com
  ok       clock      the clocks agree
  ok       keys       it publishes 2 keys
  ok       client     it refuses the made-up code, not the client
  ok       redirect   it sends people back to https://mitoshi.acme.com/auth/callback/okta
  ok       scopes     it knows openid, email, profile, groups
  ok       claims     it can send auth_time, email, groups
  skipped  level      no level is asked for; set require to demand a second factor
  ok       sign-out   a sign-out stays in Mitoshi
  ok       roles      bindings give admin, viewer
  Register at the provider:
    Redirect address                 https://mitoshi.acme.com/auth/callback/okta
    Back-channel logout              https://mitoshi.acme.com/auth/backchannel-logout/okta
  Guide: docs/AUTH-PROVIDERS.md#okta

Tokens of jobs (jobs) https://token.actions.githubusercontent.com
  ok       keys       it publishes 4 keys
  Guide: docs/DEPLOY.md#without-internet-access

result: ready
```

These addresses are the same for every provider. `<id>` is the `id` of the entry, which is its `kind` when you set none.

| Address | Where it goes |
| --- | --- |
| `<public_url>/auth/callback/<id>` | Redirect address (sign-in) |
| `<public_url>/` | Address after a sign-out, only with `logout: provider` |
| `<public_url>/auth/backchannel-logout/<id>` | Back-channel logout, where the provider has it |
| `<public_url>/auth/link/callback` | A second callback URL of the **GitHub** app, because a person links a GitHub account after the first sign-in |

Mitoshi needs three things in the ID token: `sub`, `auth_time` and the groups. `email` counts only next to `email_verified: true`.

## Okta

1. **Applications, Create App Integration**: *OIDC*, *Web Application*. Grant type *Authorization Code*.
2. **Sign-in redirect URIs**: `<public_url>/auth/callback/okta`. **Sign-out redirect URIs**: `<public_url>/`.
3. **Sign On, OpenID Connect ID Token, Edit**: group claim type *Filter*, name `groups`, *Matches regex*, `.*` (or only the groups that Mitoshi needs).
4. Assign the app to the groups that may use it.

```yaml
auth:
  providers:
    - kind: okta
      tenant: acme.okta.com
      client_id: 0oa1example
      client_secret_env: MITOSHI_OKTA_SECRET
  bindings:
    - {provider: okta, group: engineering, role: viewer, repos: acme/*}
```

- **Second factor**: demand it in the authentication policy of the app. To make Mitoshi check it as well, add `require: {amr: [mfa]}`.
- **Provisioning**: a SCIM 2.0 app with the base URL `<public_url>/scim/v2` ([AUTHZ.md](AUTHZ.md#scim-provisioning-optional)).

## Keycloak

1. **Clients, Create client**: type *OpenID Connect*, *Client authentication* on, *Standard flow* on.
2. **Valid redirect URIs**: `<public_url>/auth/callback/keycloak`. **Valid post logout redirect URIs**: `<public_url>/`.
3. **Backchannel logout URL**: `<public_url>/auth/backchannel-logout/keycloak`, with *Backchannel logout session required* on.
4. **Client scopes**, the scope `<client>-dedicated`, **Add mapper, By configuration, Group Membership**: token claim name `groups`, *Full group path* off, *Add to ID token* on.

```yaml
auth:
  providers:
    - kind: keycloak
      tenant: sso.acme.com/realms/acme
      client_id: mitoshi
      client_secret_env: MITOSHI_KEYCLOAK_SECRET
      logout: provider
  bindings:
    - {provider: keycloak, group: engineering, role: viewer}
```

- **Realm roles instead of groups**: map the roles into the ID token and set `groups_claim: realm_access.roles`. A name with dots is read as a path.
- **Second factor**: map a level to a flow in **Realm settings, General, ACR to LoA Mapping**, and set `require: {acr: [gold]}` with that name. Or give the steps of the browser flow an *Authenticator Reference* and a *max age* (in **Authentication, browser**, the cog of the step), add the mapper *Authentication Method Reference (AMR)*, and set `require: {amr: [otp]}`.
- **An example that works**: the [realm of the tests](../internal/server/testdata/keycloak/README.md) has the two clients, the mappers and the sign-out addresses. Its secrets are public test values.

## Microsoft Entra ID

1. **App registrations, New registration**: *Accounts in this organizational directory only*. Platform *Web*, redirect URI `<public_url>/auth/callback/entra`.
2. **Certificates & secrets**: a new client secret. Note the day it ends.
3. **Token configuration, Add groups claim**: *Groups assigned to the application*, in the ID token.
4. **Token configuration, Add optional claim**, token type *ID*: `auth_time`, and `amr` when you demand a second factor.

```yaml
auth:
  providers:
    - kind: entra
      tenant: 11111111-2222-3333-4444-555555555555
      client_id: 22222222-3333-4444-5555-666666666666
      client_secret_file: /run/secrets/entra
  bindings:
    - {provider: entra, group: 33333333-4444-5555-6666-777777777777, role: viewer}
```

- **Groups** arrive as object ids, so write the id in the binding. Above 200 groups Entra sends none: use *Groups assigned to the application*.
- **Tenants** `common`, `organizations` and `consumers` are refused, because they let in people of other companies.
- **Email** is never marked as verified, so bind people with groups and not with `email_domain`.
- **Second factor**: Conditional Access. To make Mitoshi check it as well, add `require: {amr: [mfa]}`.
- **Two entries for one tenant**, such as a second one that demands a second factor, need the same `client_id`. Entra gives a person another subject in each application, and Mitoshi would take them for two people.

## Google

1. **Google Cloud console, Google Auth Platform, Clients, Create client**: *Web application*, authorized redirect URI `<public_url>/auth/callback/google`.
2. **Settings, Advanced Settings**: *Session age claims* on, which sends `auth_time`. *Authentication strength claims* sends `amr`, for a second factor.
3. **Audience** and **Verification Center**: Google sends these claims to an app that is in production and verified. Until then the sign-in is refused with `auth_time_missing`.

```yaml
auth:
  providers:
    - kind: google
      client_id: 1234-example.apps.googleusercontent.com
      client_secret_env: MITOSHI_GOOGLE_SECRET
  bindings:
    - {provider: google, email_domain: acme.com, role: viewer}
```

- **Who may come in** is decided by the bindings: a person whose verified email is not in `acme.com` gets no role and no session.
- **Groups** are never sent. Bind with `email_domain`, or send groups through SCIM.
- **Sign-out** at Google does not exist for applications: leave `logout` out.

## Auth0

1. **Applications, Create Application**: *Regular Web Applications*. **Allowed Callback URLs**: `<public_url>/auth/callback/auth0`. **Allowed Logout URLs**: `<public_url>/`.
2. **Actions, Library, Build Custom**, trigger *Login / Post Login*, then add it to the flow. It puts the roles of the person in the ID token:

```js
exports.onExecutePostLogin = async (event, api) => {
  api.idToken.setCustomClaim("https://mitoshi/groups", event.authorization?.roles ?? []);
};
```

```yaml
auth:
  providers:
    - kind: auth0
      tenant: acme.eu.auth0.com
      client_id: abc123
      client_secret_env: MITOSHI_AUTH0_SECRET
      groups_claim: https://mitoshi/groups
      logout: provider
```

- **Back-channel logout**: *Settings, Advanced, OpenID Connect Back-Channel Logout* of the application.
- **Sign-out at the provider** needs *RP-Initiated Logout End Session Endpoint Discovery* in the advanced settings of the tenant. The check says when it is off.

## PingOne and PingFederate

1. **PingOne, Applications, Add**: *OIDC Web App*. **Redirect URIs**: `<public_url>/auth/callback/ping`. **Signoff URLs**: `<public_url>/`. PKCE Enforcement: *S256 Required*.
2. **Attribute Mappings**: add `groups`, mapped to *Group Names*, for the ID token.

```yaml
auth:
  providers:
    - kind: ping
      tenant: auth.pingone.eu/11111111-2222-3333-4444-555555555555
      client_id: 22222222-3333-4444-5555-666666666666
      client_secret_env: MITOSHI_PING_SECRET
      logout: provider
```

PingFederate uses the generic kind, with its own address: `kind: oidc` and `issuer: https://sso.acme.com`.

## OneLogin

1. **Applications, Add App**: *OpenId Connect (OIDC)*. **Redirect URI's**: `<public_url>/auth/callback/onelogin`. **Post Logout Redirect URIs**: `<public_url>/`.
2. **SSO**: application type *Web*, token endpoint *POST* or *Basic*.
3. **Parameters, Groups**: choose which roles or groups fill the claim `groups`.

```yaml
auth:
  providers:
    - kind: onelogin
      tenant: acme.onelogin.com
      client_id: 0123abcd
      client_secret_env: MITOSHI_ONELOGIN_SECRET
      logout: provider
```

- **Second factor**: `require: {acr: ["urn:oidc:acr:mfa"]}`.

## JumpCloud

1. **SSO Applications, Add New Application, Custom Application**: *Manage Single Sign-On*, *Configure SSO with OIDC*.
2. **Redirect URIs**: `<public_url>/auth/callback/jumpcloud`. Client authentication type *Client Secret Basic* or *Post*.
3. **Attribute Mapping**: turn on *include group attribute* with the name `groups`, and the scopes *Email* and *Profile*.

```yaml
auth:
  providers:
    - kind: jumpcloud
      client_id: 11111111-2222-3333-4444-555555555555
      client_secret_env: MITOSHI_JUMPCLOUD_SECRET
```

- **Region**: `tenant: oauth.id.eu.jumpcloud.com` or `tenant: oauth.id.in.jumpcloud.com` outside the United States.

## authentik

1. **Applications, Create with provider**: *OAuth2/OpenID Provider*, client type *Confidential*, and a signing key (without one authentik signs with the client secret, which Mitoshi refuses).
2. **Redirect URIs**: *Strict*, `<public_url>/auth/callback/authentik`.
3. The scope `profile` already carries `groups`. **Bindings** of the application decide who may use it.

```yaml
auth:
  providers:
    - kind: authentik
      tenant: auth.acme.com/application/o/mitoshi
      client_id: abc123
      client_secret_env: MITOSHI_AUTHENTIK_SECRET
      logout: provider
```

`tenant` holds the slug of the application, not of the provider.

## ZITADEL

1. **Projects, New Application**: *Web*, method *CODE* with *Basic* or *Post* client authentication. **Redirect URIs**: `<public_url>/auth/callback/zitadel`. **Post Logout URIs**: `<public_url>/`.
2. **Token Settings** of the application: *User Roles Inside ID Token* on.
3. **Roles** of the project: create them and give them to people with authorizations.

```yaml
auth:
  providers:
    - kind: zitadel
      tenant: acme-x1y2z3.us1.zitadel.cloud
      client_id: "123456789012345678"
      client_secret_env: MITOSHI_ZITADEL_SECRET
  bindings:
    - {provider: zitadel, group: maintainers, role: maintainer}
```

The group of a binding is the **key** of the role.

## GitLab

1. **Admin or group settings, Applications**: *Confidential* on, scopes `openid`, `profile` and `email`, redirect URI `<public_url>/auth/callback/gitlab`.

```yaml
auth:
  providers:
    - kind: gitlab
      tenant: gitlab.acme.com
      client_id: abc123
      client_secret_env: MITOSHI_GITLAB_SECRET
  bindings:
    - {provider: gitlab, group: acme/platform, role: admin}
```

- **Groups** are the full paths of the groups with a direct membership (`groups_direct`). Leave `tenant` out for `gitlab.com`.
- **Sign-out** at GitLab does not exist for applications: leave `logout` out.

## Amazon Cognito

1. **User pools, App clients, Create**: *Traditional web application*, with a client secret. OAuth grant *Authorization code grant*, scopes `openid`, `email` and `profile`.
2. **Allowed callback URLs**: `<public_url>/auth/callback/cognito`. **Allowed sign-out URLs**: `<public_url>/`.
3. **Groups** of the user pool are sent as `cognito:groups` without a setting.

```yaml
auth:
  providers:
    - kind: cognito
      tenant: eu-west-1_AbCdEfGhI
      client_id: 1example23456789
      client_secret_env: MITOSHI_COGNITO_SECRET
      logout: provider
```

`tenant` is the id of the user pool, and holds the region. The user pool needs a domain.

## AD FS

For AD FS 2019 and later. The certificate of AD FS must be one that the machine of Mitoshi trusts.

1. **Application Groups, Add**: *Server application accessing a web API*. **Redirect URI**: `<public_url>/auth/callback/adfs`; add `<public_url>/` for the sign-out. *Generate a shared secret*.
2. The **identifier** of the web API must be the client identifier of the server application, or no extra claim reaches the ID token.
3. **Application permissions**: `openid`, `email`, `profile` and `allatclaims`.
4. **Issuance transform rules** of the web API: *Send LDAP Attributes as Claims*, *Token-Groups - Unqualified Names* to *Group*.

```yaml
auth:
  providers:
    - kind: adfs
      tenant: fs.acme.com
      client_id: 11111111-2222-3333-4444-555555555555
      client_secret_env: MITOSHI_ADFS_SECRET
      logout: provider
```

- **Email** is never marked as verified, so bind people with groups.
- **SAML only?** Put an OpenID Connect provider such as Keycloak in front of it.

## Any other provider

Every provider that speaks OpenID Connect works with the generic kind.

1. A **confidential** web client with the authorization code flow. PKCE `S256` is always sent.
2. The ID token signed with `RS256` or `ES256`; `HS256` is refused.
3. The claims `sub` and `auth_time`, and the groups in the ID token.

```yaml
auth:
  providers:
    - id: corp
      kind: oidc
      display_name: Acme SSO
      issuer: https://idp.acme.com
      client_id: mitoshi
      client_secret_env: MITOSHI_CORP_SECRET
      groups_claim: roles
```

`issuer` is the text that the provider writes in its tokens, to the last slash. The check shows it when the two differ.

## GitHub

1. **Settings, Developer settings, GitHub Apps** (or `mitoshi server --config server.yaml --setup`, which makes the app for you). **Callback URLs**: `<public_url>/auth/callback` and `<public_url>/auth/link/callback`.

```yaml
github:
  client_id: Iv1.abc
  client_secret_env: MITOSHI_GITHUB_SECRET
```

- With GitHub alone there is nothing else to configure. Next to other providers, add `- kind: github` to `auth.providers`.
- **Second factor**: demand it in the settings of the GitHub organization. GitHub does not report it to applications, so `require` is refused here.
