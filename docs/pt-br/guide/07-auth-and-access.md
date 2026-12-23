# Login e acesso

<!-- description: Como as pessoas entram, quem vê qual repositório, os papéis e os vínculos que os dão, quem não tem conta no GitHub e o login no terminal. -->

Isto vale para o `mitoshi server`. Na sua máquina (`serve`, `watch`, `tui`) não há login: o servidor só escuta nela e usa o seu próprio token. O modelo de quem pode o quê está descrito em [AUTHZ.md](../AUTHZ.md).

## O que existe hoje

| O que dá para fazer | Como |
|---|---|
| Entrar com o GitHub OAuth | `github.client_id`, `client_secret_env` e `session_key_env`; PKCE no caminho pelo navegador |
| Vários provedores ao mesmo tempo | `auth.providers`: `github`, qualquer emissor `oidc` ou um modelo pronto (Okta, Keycloak, Entra ID, Google, Auth0, PingOne, OneLogin, JumpCloud, authentik, ZITADEL, GitLab, Amazon Cognito, AD FS). A página de login tem um botão para cada um |
| Conferir antes que alguém entre | `mitoshi auth check --config <file>` testa cada provedor e diz o que consertar |
| Um segundo fator | `require` em um provedor recusa um login sem o `acr` ou o `amr` que você indica, ou um velho demais |
| Sair também no provedor | `logout: provider` encerra as duas sessões; sair no provedor encerra a sessão aqui ([AUTH.md](../AUTH.md#sign-out)) |
| Chaves e segredos em arquivos | `session_key_file`, `client_secret_file` e o arquivo do token SCIM são lidos de novo quando mudam ([AUTH.md](../AUTH.md#keys-that-rotate)) |
| Papéis por vínculos | `auth.bindings` liga um grupo do provedor de identidade, um time do GitHub, uma organização do GitHub ou um domínio de e-mail conferido a `viewer`, `maintainer`, `admin` ou `auditor`, se quiser por padrão de repositório. Sem nenhum vínculo que combine, não há acesso |
| Papéis e regras de um arquivo de política | `policy_file`; regras de permitir e negar por cima dos papéis |
| A página de acesso | **Settings, Access** mostra quem está conectado e o vínculo que deu cada papel, desconecta uma pessoa, muda os vínculos linha por linha (com `auth.bindings_file` eles sobrevivem a um reinício) e confere o que uma pessoa receberia antes de ela entrar |
| Login pelo terminal | `mitoshi login --server <url>` roda o login por dispositivo do GitHub através do servidor do time |
| Registro de auditoria | Entradas, recusas, leituras e ações administrativas; veja [auditoria e governança](../GOVERNANCE.md). Ele também pode [ir para o seu SIEM](../GOVERNANCE.md#audit-stream) à medida que é escrito |
| Provisionamento por SCIM 2.0 | `scim_token_env`; Okta e Entra ID criam, atualizam, desativam e apagam pessoas e grupos; uma desativação encerra as sessões da pessoa; `scim_group_roles` liga um grupo a um papel |
| Sessões divididas entre réplicas | `platform.mode: ha` guarda as sessões no Postgres, então um reinício não desconecta ninguém |

Os campos de um provedor e de um vínculo, a renovação e a duração de uma sessão estão em [AUTH.md](../AUTH.md). O bloco antigo `identity`, com um provedor só, ainda funciona; ele não pode ser combinado com `auth.providers`.

## Como o acesso é decidido

Um repositório só é mostrado quando as duas checagens passam em cada pedido. O GitHub tem de dizer que a pessoa conectada consegue lê-lo (conferido com o token dela, guardado por no máximo 60 s), e as regras têm de permitir a ação. O token da instalação do App não responde por uma pessoa, a não ser nos repositórios que um vínculo abre para [quem não tem conta no GitHub](#people-without-a-github-account). A resposta, quando nada diz o contrário, é não.

## Provedores

Qualquer emissor OpenID Connect funciona. A forma com um provedor só, abaixo, usa o bloco `identity`; para vários provedores ou modelos prontos, use `auth.providers` ([AUTH.md](../AUTH.md#providers)). Configure na configuração do servidor:

```json
{
  "identity": {
    "provider": "oidc",
    "issuer": "https://idp.example.com/realms/acme",
    "client_id": "mitoshi",
    "client_secret_env": "MITOSHI_IDP_SECRET",
    "groups_claim": "groups",
    "scopes": ["openid", "email", "profile"],
    "scim_token_env": "MITOSHI_SCIM_TOKEN"
  },
  "policy_file": "/etc/mitoshi/policy.json"
}
```

Para também dar papéis por grupos do SCIM, acrescente `"scim_group_roles": [{"group": "Platform Admins", "role": "admin"}]` ao bloco `identity`; isso precisa de `auth.bindings` ou `auth.bindings_file`. O endereço é `<public_url>/scim/v2`; veja [AUTHZ.md](../AUTHZ.md#scim-provisioning-optional).

Os campos exatos para preencher no Okta, no Keycloak, no Entra ID, no Google e em mais dez estão em [AUTH-PROVIDERS.md](../AUTH-PROVIDERS.md). Nenhum provedor é obrigatório: um servidor do time funciona só com o GitHub, e o `mitoshi serve` não tem login.

Registre dois endereços de volta. O provedor recebe `<public_url>/auth/callback`. O GitHub OAuth App recebe `<public_url>/auth/link/callback` com `oidc`, ou `<public_url>/auth/callback` com `github`. Com um provedor de identidade, a pessoa também precisa ligar um login do GitHub antes que qualquer repositório responda; até lá a resposta é `403 account link required`.

## Papéis e regras

| Papel | Ações |
|---|---|
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | as do viewer mais `export` (a análise em Markdown, os logs dos jobs), `use_ai`, `act_github` e `share_dashboards` (compartilhar, mudar e apagar os [quadros](03-the-portal.md#the-dashboard) que todos veem; cada vez fica no registro de auditoria) |
| `admin` | as do maintainer mais `admin_audit`, `admin_access`, `admin_settings`, `admin_ai` e `admin_erasure` |
| `auditor` | só `admin_audit` |

Um `policy.json` mínimo, que dá ao grupo `engineering` o acesso de maintainer a um dono:

```json
{
  "version": 1,
  "roles": { "maintainer": ["engineering"] },
  "rules": [
    { "id": "engineering", "effect": "allow",
      "subject": { "roles": ["maintainer"] }, "resource": { "owners": ["acme"] } }
  ]
}
```

Um `deny` que combina sempre ganha; senão, o primeiro `allow` que combina decide; senão, é não. Campos desconhecidos são recusados na leitura. O arquivo é lido no início, então reinicie para mudá-lo. Todos os campos de uma regra, mais exemplos e a análise de como alguém tentaria contornar isso estão em [AUTHZ.md](../AUTHZ.md).

## Vínculos de papéis

Um vínculo dá um papel a todos que cumprem uma condição em um provedor.

```json
{
  "auth": {
    "bindings": [
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "engineering", "role": "maintainer", "repos": "acme/*"}
    ],
    "bindings_file": "/var/lib/mitoshi/bindings.json"
  }
}
```

Uma pessoa recebe os papéis de todos os vínculos que combinam, e a leitura no GitHub continua sendo necessária para cada repositório. Os vínculos são conferidos de novo no máximo a cada 5 minutos, então quem saiu de um time perde a sessão no primeiro pedido depois disso. Os campos e as regras: [AUTH.md](../AUTH.md#bindings).

### Quem não tem conta no GitHub

Quem testa e quem gerencia muitas vezes não tem uma conta paga no GitHub. Acrescente `"without_github": true` a um vínculo, ou ligue **Without a GitHub account** (sem uma conta do GitHub) na linha dele em **Settings, Access**, e as pessoas que combinam leem as execuções dos repositórios que ele cita:

```json
{"provider": "okta", "group": "testers", "role": "viewer", "repos": ["acme/site"], "without_github": true}
```

Isso começa desligado. Precisa do GitHub App, de um provedor da empresa, do papel `viewer` e de cada repositório pelo nome completo. Essas pessoas leem execuções, tempos, testes e o diagnóstico. Elas não recebem o código, os logs inteiros, exportações, tokens de API nem nenhuma ação, e cada leitura entra no registro de auditoria com `via=github-app`. Um administrador só pode abrir um repositório que a própria conta dele no GitHub lê. Leia o que você está aceitando antes de ligar: [AUTHZ.md](../AUTHZ.md#people-without-a-github-account).

## Login no terminal

```sh
mitoshi login --server https://actions.example.org
```

O comando roda o login por dispositivo do GitHub através do servidor e guarda uma sessão assinada em `$XDG_CONFIG_HOME/mitoshi/keyring/`. `mitoshi tui --server`, `analyze --server`, `token --server` e `logout --server` a usam. O servidor precisa ter o GitHub como uma das formas de login.

## Máquinas

Os samplers se identificam com o token OIDC do job (`oidc.issuer`, `oidc.audience`) e nunca recebem a sessão de uma pessoa. Os webhooks são conferidos por HMAC.

## Dividir um servidor local

`serve --addr 0.0.0.0:7788` é recusado sem `--allow-remote`. Com essa opção, o servidor imprime um endereço de uso único (`/?access=...`); abri-lo conecta aquele navegador por 30 dias, também quando o servidor reinicia. Um servidor em `127.0.0.1` pede o mesmo quando pode [agir no GitHub](../CONFIG.md#github-actions).

O endereço funciona para um navegador, e o robô de um chat que o olha para fazer um [cartão](03-the-portal.md#the-card-of-a-link) não o gasta. Para outro navegador, inicie o servidor de novo: ele imprime um endereço novo, e os navegadores já conectados continuam. Para desconectar todos, apague `browsers.json` na pasta de estado (`~/.local/state/mitoshi`) com o servidor parado. O arquivo guarda hashes, nunca o que um navegador envia. Para mais de uma pessoa, use o servidor do time.
