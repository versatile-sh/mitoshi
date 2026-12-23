# Provedores de identidade

<!-- description: Os campos exatos para preencher no Okta, Keycloak, Entra ID, Google e em mais dez, e a checagem que diz o que consertar. -->

Os campos exatos de cada provedor. O que as opções querem dizer está em [AUTH.md](AUTH.md#providers). Nenhum provedor é obrigatório: o `mitoshi serve` não tem login, e um servidor do time funciona só com o [GitHub](#github). Os nomes em itálico são os que o provedor mostra na tela dele, em inglês.

Depois de mudar algo, rode a checagem. Ela não conecta ninguém e diz o que consertar:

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

Estes endereços são os mesmos para todos os provedores. `<id>` é o `id` da entrada, que é o `kind` dela quando você não define nenhum.

| Endereço | Onde ele entra |
| --- | --- |
| `<public_url>/auth/callback/<id>` | O endereço de volta do login |
| `<public_url>/` | O endereço depois de sair, só com `logout: provider` |
| `<public_url>/auth/backchannel-logout/<id>` | O back-channel logout, quando o provedor tem |
| `<public_url>/auth/link/callback` | Um segundo endereço de volta, no App do **GitHub**, porque cada pessoa liga uma conta do GitHub depois do primeiro login |

O Mitoshi precisa de três coisas no ID token: `sub`, `auth_time` e os grupos. O `email` só conta ao lado de `email_verified: true`.

## Okta

1. **Applications, Create App Integration**: *OIDC*, *Web Application*. Grant type *Authorization Code*.
2. **Sign-in redirect URIs**: `<public_url>/auth/callback/okta`. **Sign-out redirect URIs**: `<public_url>/`.
3. **Sign On, OpenID Connect ID Token, Edit**: o tipo do claim de grupos *Filter*, com o nome `groups`, *Matches regex*, `.*` (ou só os grupos de que o Mitoshi precisa).
4. Dê o aplicativo aos grupos que podem usá-lo.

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

- **Segundo fator**: exija-o na política de autenticação do aplicativo. Para o Mitoshi também conferir, acrescente `require: {amr: [mfa]}`.
- **Provisionamento**: um aplicativo SCIM 2.0 com o endereço de base `<public_url>/scim/v2` ([AUTHZ.md](AUTHZ.md#scim-provisioning-optional)).

## Keycloak

1. **Clients, Create client**: tipo *OpenID Connect*, *Client authentication* ligado, *Standard flow* ligado.
2. **Valid redirect URIs**: `<public_url>/auth/callback/keycloak`. **Valid post logout redirect URIs**: `<public_url>/`.
3. **Backchannel logout URL**: `<public_url>/auth/backchannel-logout/keycloak`, com *Backchannel logout session required* ligado.
4. **Client scopes**, o escopo `<client>-dedicated`, **Add mapper, By configuration, Group Membership**: o nome do claim no token `groups`, *Full group path* desligado, *Add to ID token* ligado.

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

- **Papéis do realm no lugar de grupos**: ponha os papéis no ID token e use `groups_claim: realm_access.roles`. Um nome com pontos é lido como um caminho.
- **Segundo fator**: ligue um nível a um fluxo em **Realm settings, General, ACR to LoA Mapping** e use `require: {acr: [gold]}` com esse nome. Ou dê às etapas do fluxo do navegador uma *Authenticator Reference* e um *max age* (em **Authentication, browser**, a engrenagem da etapa), acrescente o mapeador *Authentication Method Reference (AMR)* e use `require: {amr: [otp]}`.
- **Um exemplo que funciona**: o [realm dos testes](../../internal/server/testdata/keycloak/README.md) tem os dois clientes, os mapeadores e os endereços de saída. Os segredos dele são valores públicos de teste.

## Microsoft Entra ID

1. **App registrations, New registration**: *Accounts in this organizational directory only*. Plataforma *Web*, endereço de volta `<public_url>/auth/callback/entra`.
2. **Certificates & secrets**: um segredo de cliente novo. Anote o dia em que ele vence.
3. **Token configuration, Add groups claim**: *Groups assigned to the application*, no ID token.
4. **Token configuration, Add optional claim**, tipo de token *ID*: `auth_time`, e `amr` quando você exige um segundo fator.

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

- **Os grupos** chegam como ids de objeto, então escreva o id no vínculo. Acima de 200 grupos o Entra não envia nenhum: use *Groups assigned to the application*.
- **Os tenants** `common`, `organizations` e `consumers` são recusados, porque deixam entrar pessoas de outras empresas.
- **O e-mail** nunca vem marcado como conferido, então ligue as pessoas por grupos e não por `email_domain`.
- **Segundo fator**: Conditional Access. Para o Mitoshi também conferir, acrescente `require: {amr: [mfa]}`.
- **Duas entradas para um tenant**, como uma segunda que exige um segundo fator, precisam do mesmo `client_id`. O Entra dá a uma pessoa um identificador diferente em cada aplicativo, e o Mitoshi pensaria que são duas pessoas.

## Google

1. **Google Cloud console, Google Auth Platform, Clients, Create client**: *Web application*, com o endereço de volta autorizado `<public_url>/auth/callback/google`.
2. **Settings, Advanced Settings**: *Session age claims* ligado, que envia `auth_time`. *Authentication strength claims* envia `amr`, para um segundo fator.
3. **Audience** e **Verification Center**: o Google envia esses claims a um aplicativo que está em produção e foi verificado. Até lá o login é recusado com `auth_time_missing`.

```yaml
auth:
  providers:
    - kind: google
      client_id: 1234-example.apps.googleusercontent.com
      client_secret_env: MITOSHI_GOOGLE_SECRET
  bindings:
    - {provider: google, email_domain: acme.com, role: viewer}
```

- **Quem pode entrar** é decidido pelos vínculos: uma pessoa cujo e-mail conferido não é de `acme.com` não recebe nenhum papel nem sessão.
- **Os grupos** nunca são enviados. Use `email_domain` no vínculo, ou envie os grupos por SCIM.
- **Sair** no Google não existe para aplicativos: deixe `logout` de fora.

## Auth0

1. **Applications, Create Application**: *Regular Web Applications*. **Allowed Callback URLs**: `<public_url>/auth/callback/auth0`. **Allowed Logout URLs**: `<public_url>/`.
2. **Actions, Library, Build Custom**, gatilho *Login / Post Login*, e depois acrescente ao fluxo. Isso põe os papéis da pessoa no ID token:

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

- **Back-channel logout**: *Settings, Advanced, OpenID Connect Back-Channel Logout* do aplicativo.
- **Sair também no provedor** precisa de *RP-Initiated Logout End Session Endpoint Discovery* nas opções avançadas do tenant. A checagem diz quando está desligado.

## PingOne e PingFederate

1. **PingOne, Applications, Add**: *OIDC Web App*. **Redirect URIs**: `<public_url>/auth/callback/ping`. **Signoff URLs**: `<public_url>/`. PKCE Enforcement: *S256 Required*.
2. **Attribute Mappings**: acrescente `groups`, ligado a *Group Names*, para o ID token.

```yaml
auth:
  providers:
    - kind: ping
      tenant: auth.pingone.eu/11111111-2222-3333-4444-555555555555
      client_id: 22222222-3333-4444-5555-666666666666
      client_secret_env: MITOSHI_PING_SECRET
      logout: provider
```

O PingFederate usa o tipo geral, com o próprio endereço: `kind: oidc` e `issuer: https://sso.acme.com`.

## OneLogin

1. **Applications, Add App**: *OpenId Connect (OIDC)*. **Redirect URI's**: `<public_url>/auth/callback/onelogin`. **Post Logout Redirect URIs**: `<public_url>/`.
2. **SSO**: tipo de aplicativo *Web*, token endpoint *POST* ou *Basic*.
3. **Parameters, Groups**: escolha quais papéis ou grupos preenchem o claim `groups`.

```yaml
auth:
  providers:
    - kind: onelogin
      tenant: acme.onelogin.com
      client_id: 0123abcd
      client_secret_env: MITOSHI_ONELOGIN_SECRET
      logout: provider
```

- **Segundo fator**: `require: {acr: ["urn:oidc:acr:mfa"]}`.

## JumpCloud

1. **SSO Applications, Add New Application, Custom Application**: *Manage Single Sign-On*, *Configure SSO with OIDC*.
2. **Redirect URIs**: `<public_url>/auth/callback/jumpcloud`. Tipo de autenticação do cliente *Client Secret Basic* ou *Post*.
3. **Attribute Mapping**: ligue *include group attribute* com o nome `groups`, e os escopos *Email* e *Profile*.

```yaml
auth:
  providers:
    - kind: jumpcloud
      client_id: 11111111-2222-3333-4444-555555555555
      client_secret_env: MITOSHI_JUMPCLOUD_SECRET
```

- **Região**: `tenant: oauth.id.eu.jumpcloud.com` ou `tenant: oauth.id.in.jumpcloud.com` fora dos Estados Unidos.

## authentik

1. **Applications, Create with provider**: *OAuth2/OpenID Provider*, tipo de cliente *Confidential*, e uma chave de assinatura (sem ela o authentik assina com o segredo do cliente, o que o Mitoshi recusa).
2. **Redirect URIs**: *Strict*, `<public_url>/auth/callback/authentik`.
3. O escopo `profile` já traz `groups`. Os **Bindings** do aplicativo decidem quem pode usá-lo.

```yaml
auth:
  providers:
    - kind: authentik
      tenant: auth.acme.com/application/o/mitoshi
      client_id: abc123
      client_secret_env: MITOSHI_AUTHENTIK_SECRET
      logout: provider
```

`tenant` é o slug do aplicativo, e não o do provedor.

## ZITADEL

1. **Projects, New Application**: *Web*, método *CODE* com autenticação do cliente *Basic* ou *Post*. **Redirect URIs**: `<public_url>/auth/callback/zitadel`. **Post Logout URIs**: `<public_url>/`.
2. **Token Settings** do aplicativo: *User Roles Inside ID Token* ligado.
3. **Roles** do projeto: crie os papéis e dê a cada pessoa por uma autorização.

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

O grupo de um vínculo é a **chave** do papel.

## GitLab

1. **Admin ou as configurações de um grupo, Applications**: *Confidential* ligado, escopos `openid`, `profile` e `email`, endereço de volta `<public_url>/auth/callback/gitlab`.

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

- **Os grupos** são os caminhos completos dos grupos em que a pessoa participa direto (`groups_direct`). Deixe `tenant` de fora para `gitlab.com`.
- **Sair** no GitLab não existe para aplicativos: deixe `logout` de fora.

## Amazon Cognito

1. **User pools, App clients, Create**: *Traditional web application*, com um segredo de cliente. Grant do OAuth *Authorization code grant*, escopos `openid`, `email` e `profile`.
2. **Allowed callback URLs**: `<public_url>/auth/callback/cognito`. **Allowed sign-out URLs**: `<public_url>/`.
3. **Os grupos** do user pool são enviados como `cognito:groups`, sem nenhuma opção.

```yaml
auth:
  providers:
    - kind: cognito
      tenant: eu-west-1_AbCdEfGhI
      client_id: 1example23456789
      client_secret_env: MITOSHI_COGNITO_SECRET
      logout: provider
```

`tenant` é o id do user pool e contém a região. O user pool precisa de um domínio.

## AD FS

Para o AD FS 2019 e mais novos. O certificado do AD FS tem de ser um em que a máquina do Mitoshi confia.

1. **Application Groups, Add**: *Server application accessing a web API*. **Redirect URI**: `<public_url>/auth/callback/adfs`; acrescente `<public_url>/` para a saída. *Generate a shared secret*.
2. O **identificador** da web API tem de ser o identificador de cliente da aplicação de servidor; senão, nenhum claim a mais chega ao ID token.
3. **Application permissions**: `openid`, `email`, `profile` e `allatclaims`.
4. **Issuance transform rules** da web API: *Send LDAP Attributes as Claims*, *Token-Groups - Unqualified Names* para *Group*.

```yaml
auth:
  providers:
    - kind: adfs
      tenant: fs.acme.com
      client_id: 11111111-2222-3333-4444-555555555555
      client_secret_env: MITOSHI_ADFS_SECRET
      logout: provider
```

- **O e-mail** nunca vem marcado como conferido, então ligue as pessoas por grupos.
- **Só SAML?** Ponha na frente um provedor OpenID Connect, como o Keycloak.

## Qualquer outro provedor

Todo provedor que fala OpenID Connect funciona com o tipo geral.

1. Um cliente web **confidencial** com o fluxo de código de autorização. O PKCE `S256` sempre é enviado.
2. O ID token assinado com `RS256` ou `ES256`; `HS256` é recusado.
3. Os claims `sub` e `auth_time`, e os grupos no ID token.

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

`issuer` é o texto que o provedor escreve nos tokens dele, até a última barra. A checagem o mostra quando os dois são diferentes.

## GitHub

1. **Settings, Developer settings, GitHub Apps** (ou `mitoshi server --config server.yaml --setup`, que cria o App para você). **Callback URLs**: `<public_url>/auth/callback` e `<public_url>/auth/link/callback`.

```yaml
github:
  client_id: Iv1.abc
  client_secret_env: MITOSHI_GITHUB_SECRET
```

- Só com o GitHub não há mais nada para configurar. Ao lado de outros provedores, acrescente `- kind: github` a `auth.providers`.
- **Segundo fator**: exija-o nas configurações da organização no GitHub. O GitHub não o informa aos aplicativos, então `require` é recusado aqui.
