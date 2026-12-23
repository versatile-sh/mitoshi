# Modelo de autorização

<!-- description: Quem pode ver o quê no servidor do time: o login, a ligação com o GitHub, o arquivo de política, a auditoria e o que cada endereço exige. -->

Esta página descreve quem pode ver o quê no `mitoshi server`: o login, a ligação com uma conta do GitHub, o arquivo de política, o registro de auditoria e os jeitos pelos quais um pedido poderia tentar contornar tudo isso.

## O modelo em um parágrafo

Uma pessoa entra com o GitHub OAuth ou com o provedor de identidade da empresa (Okta, Keycloak, Entra ID, Google Workspace ou qualquer emissor OpenID Connect; SAML, pela ponte OIDC do provedor). Com um provedor de identidade, a pessoa também precisa ligar um login do GitHub. Um repositório só é mostrado quando **as duas** checagens passam em cada pedido: o GitHub diz que o login ligado pode ler o repositório (conferido com o token da própria pessoa, e guardado por no máximo 60 s), e as regras da organização permitem a ação. O token de instalação do GitHub App nunca responde no lugar de uma pessoa, com uma exceção, que fica desligada até um vínculo pedir por ela: [pessoas sem conta no GitHub](#people-without-a-github-account). Quando nada diz o contrário, a resposta é não.

## Modo simples

Sem arquivo de política, sem regras na própria configuração e sem vínculos, um servidor que só usa o GitHub roda no modo simples: `access.default_role` (no início `viewer`; `maintainer` ou `none` também valem) é o papel de toda pessoa que entra, e `access.admins` acrescenta `admin` aos logins da lista. A política que já vem pronta vale (cada papel permite as ações dele em todos os repositórios) depois da checagem de leitura no GitHub, que continua sendo o teto. Veja [AUTH.md](AUTH.md#simple-mode-no-bindings). Qualquer política, vínculo ou provedor OIDC desliga esse modo.

## Configuração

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

| Campo | Significado |
| --- | --- |
| `identity.provider` | `github` (no início) ou `oidc` |
| `identity.issuer` | O emissor, em HTTPS; a descoberta é feita em `<issuer>/.well-known/openid-configuration`, e o `issuer` que está lá tem de ser exatamente igual a este valor. Use o emissor do seu próprio tenant (Entra ID: `https://login.microsoftonline.com/<tenant>/v2.0`), nunca o `common`, que serve a vários |
| `identity.client_id`, `client_secret_env` ou `client_secret_file` | O cliente confidencial registrado no provedor; o segredo é lido da variável de ambiente indicada, ou do arquivo, e de novo quando ele muda |
| `identity.groups_claim` | O nome do claim do ID token que traz os grupos, uma lista ou um texto só (no início `groups`). São lidos no máximo 500 grupos |
| `identity.scopes` | Tem de conter `openid` |
| `identity.require`, `identity.logout` | O nível de login que é exigido, e se uma saída também encerra a sessão no provedor ([AUTH.md](AUTH.md#a-second-factor)) |
| `identity.scim_token_env` ou `identity.scim_token_file` | Opcional. O token de pelo menos 32 bytes, em uma variável ou em um arquivo com um token por linha; liga o endereço do SCIM 2.0 em `/scim/v2` |
| `identity.scim_group_roles` | Uma lista opcional de `{"group", "role", "repos"}`. Todos no grupo do SCIM com aquele `displayName` (sem diferença de maiúsculas) recebem o papel, limitado aos padrões de `repos` quando eles existem. Precisa do token e de `auth.bindings` ou `auth.bindings_file` |
| `policy_file` | O caminho do `policy.json`. Obrigatório com `oidc`; com `github`, ele acrescenta as mesmas regras por cima da checagem de permissão no GitHub |

Esta é a forma curta, para um provedor só. Com `auth.providers` ([AUTH.md](AUTH.md#providers)), o provisionamento fica em `auth.scim`: `provider`, `token_env` ou `token_file`, e `group_roles`. `provider` é o id do provedor cujas pessoas estão no diretório, e pode ficar de fora quando só há um.

Registre dois endereços de volta: o provedor recebe `<public_url>/auth/callback`; o aplicativo OAuth do GitHub recebe `<public_url>/auth/link/callback` quando o provedor é `oidc`, ou `<public_url>/auth/callback` quando é `github`. O arquivo de política é lido no início; para mudá-lo, reinicie o servidor.

## Login e ligação

1. `GET /auth/login` leva ao provedor com o fluxo de código de autorização, PKCE `S256`, um `state` aleatório preso a um cookie assinado, um `nonce` aleatório e `max_age=43200`.
2. `GET /auth/callback` troca o código (com o segredo do cliente e o verificador do PKCE) e verifica o ID token: a assinatura (RS256 ou ES256 com as chaves de `jwks_uri`, que podem ser trocadas, nenhuma com menos de 2048 bits), `iss`, `aud` (e `azp` quando há várias audiências), `exp`, `nbf`, `iat`, o `nonce`, um `sub` presente, um `auth_time` de no máximo 12 h atrás e o nível de `require`, quando o provedor tem um ([AUTH.md](AUTH.md#a-second-factor)). O resultado é uma **sessão ainda sem ligação**, que dura 10 minutos e não lê nada.
3. `GET /auth/link` começa uma etapa de login no GitHub presa a essa sessão; `GET /auth/link/callback` a termina. Quando um vínculo ou uma regra deixa a conta entrar, o servidor registra a pessoa (o emissor e o identificador dela) com o login do GitHub e abre uma nova **sessão ligada**, com um id novo. Uma pessoa nunca pode ser ligada a um segundo login, e um login nunca pode ser tomado por uma segunda pessoa, até um administrador [soltar a ligação](AUTH.md#release-a-github-account). O mesmo identificador em dois emissores são duas pessoas. `links`, no arquivo de política, fixa pares com antecedência (chave: o identificador no provedor ou o e-mail conferido; valor: o login do GitHub).
4. Até a ligação existir, todo endereço de repositório responde `403 account link required`, antes mesmo de o repositório ser olhado. `/api/config` diz `"linked": false`.
5. Quem combina com um vínculo que tem `without_github` pula a ligação: vai para o painel com uma sessão inteira e vê o que aquele vínculo abre, e nada mais. Quando outros vínculos que precisam do GitHub também combinam com a pessoa, o servidor oferece a ligação primeiro, e esses papéis esperam por ela.

A sessão dura no máximo 12 h (`session.ttl_minutes` muda isso) e nunca passa da hora do login no provedor mais 12 h (`min(now + 12 h, auth_time + 12 h)`); depois disso a pessoa entra de novo. `require.max_age_minutes` encurta as duas coisas. Uma saída, aqui ou no provedor ([AUTH.md](AUTH.md#sign-out)), derruba a sessão e esvazia o cache de permissões daquela pessoa.

As regras só usam o e-mail quando o token traz `email_verified: true`. O Entra ID não envia esse claim na maioria dos tenants, então escreva as regras do Entra com grupos ou com um claim que você controla, e não com `email_domains`.

## Pessoas sem conta no GitHub

Testadores e gestores muitas vezes têm uma conta da empresa e nenhuma conta paga no GitHub. No início eles não veem nada, porque a permissão do GitHub é o teto, e não há uma conta do GitHub sobre a qual perguntar. Um vínculo pode abrir uma exceção para eles:

```json
{ "provider": "okta", "group": "testers", "role": "viewer", "repos": ["acme/site", "acme/checkout"], "without_github": true }
```

**A decisão.** Nos repositórios que este vínculo cita, e só neles, o vínculo e uma leitura do GitHub App tomam o lugar da leitura da pessoa. Todo o resto continua como é: a lista de repositórios permitidos em `repos`, a política com as regras que negam, o registro de auditoria, os limites.

| Regra | Por quê |
| --- | --- |
| Começa desligada, e liga em um vínculo por vez | Ninguém entra por aqui por causa de uma atualização. Quem revisa a configuração acha todas as exceções pela palavra `without_github` |
| Só para um `group` ou um `email_domain` de um provedor da empresa | Um time ou uma organização do GitHub já precisa de uma conta no GitHub |
| O papel `viewer` e nenhum outro: `read_runs`, `read_samples`, `read_analysis` | O resto muda alguma coisa, sai do servidor ou custa dinheiro. Nenhuma regra da política consegue ampliar isso: o motor recusa todas as outras ações antes de ler as regras |
| Cada repositório pelo nome completo, sem padrões | Um padrão abriria repositórios que ainda não existem |
| O GitHub App lê o repositório, há no máximo 60 s, com o mesmo nome | Um App que perdeu um repositório, ou um repositório que mudou de nome, fecha o acesso. Sem um App (`github.app_id`), a configuração é recusada |
| Nenhum texto de código: diffs e discussões de pull requests, arquivos de workflow | É para isso que serve uma conta no GitHub. Essas rotas respondem `403 account link required` |
| Nenhum log completo, nenhuma exportação, nenhuma mídia dos testes de navegador | Eles precisam de `export`, que um viewer não tem |
| Nenhum token de API, nenhum `mitoshi login`, nenhum MCP, nenhum assistente, nenhuma ação no GitHub | Cada um deles age com uma conta do GitHub |
| Um administrador só abre no painel um repositório que a própria conta dele no GitHub lê | Um administrador do Mitoshi não pode passar por cima do GitHub editando um vínculo. Quem edita o arquivo de configuração já tem a chave do App |
| `via=github-app` em toda decisão no registro de auditoria, `access=without-github` no login | Um auditor acha cada uma dessas leituras, e o vínculo que a abriu |

Um `auditor` também pode ter a opção, sem `repos`: ele lê o registro de auditoria, a página de conformidade e as regras da política, que são dados deste servidor e não do GitHub, e nenhum repositório.

Uma sessão sem conta do GitHub dura tanto quanto qualquer outra ([AUTH.md](AUTH.md#session-lifetime-rotation-and-logout)) e acaba quando o vínculo é tirado, quando o SCIM desativa a pessoa, quando um administrador a desconecta ou quando o provedor envia um aviso de saída. Se a pessoa ligar uma conta do GitHub mais tarde, os outros vínculos dela começam a contar, e nos repositórios citados o vínculo continua bastando, mesmo quando o GitHub a recusa.

**O que você aceita quando liga isto:**

- O GitHub deixa de ter a última palavra nesses repositórios. Quem preenche o grupo no provedor de identidade decide quem os lê. Revise esse grupo com o mesmo cuidado de uma lista de acesso.
- Nomes de jobs, nomes de testes, mensagens de falha e as linhas do log em volta de uma falha podem citar código ou dados. Um viewer vê tudo isso. Não abra um repositório cujos testes imprimem o que essas pessoas não podem ler.
- Tirar alguém de um grupo vale no próximo login da pessoa, e não em um minuto, como no GitHub. Limite a sessão com `require.max_age_minutes`, ou envie a mudança com uma desativação pelo SCIM ou um aviso de saída do provedor.
- Um nome não é uma identidade. Se um repositório é apagado e outro fica com o nome dele, o vínculo abre o novo. Tire o vínculo junto com o repositório.
- Uma regra que nega e lista `logins` não pode ser comparada com quem não tem login, então ela recusa essas pessoas. Isso é de propósito.

**O que foi descartado.** Uma única conta do GitHub para todas elas: o registro de auditoria não diria o nome de ninguém. Uma ação nova na política para o texto do código: as políticas que já existem perderiam o diff para todo mundo. Repositórios por padrão de nome, ou um papel acima de viewer: cada um deles transforma uma exceção em um segundo sistema de permissões ao lado do GitHub.

`mitoshi access explain --config <file> --user <login> --repo <owner/name>` também diz quais vínculos abrem o repositório para pessoas sem conta no GitHub.

## Arquivo de política

O `policy.json` tem `version` (sempre `1`), `roles`, `rules` e, se você quiser, `links`. Campos desconhecidos são recusados na leitura, para que um erro de digitação nunca amplie o acesso em silêncio.

**Os papéis** levam os grupos do provedor a um conjunto fixo de ações:

| Papel | Ações |
| --- | --- |
| `viewer` | `read_runs`, `read_samples`, `read_analysis` |
| `maintainer` | As de viewer, mais `export`, `use_ai`, `act_github` e `share_dashboards` |
| `admin` | As de maintainer, mais `admin_audit`, `admin_access`, `admin_settings`, `admin_ai` e `admin_erasure` |
| `auditor` | Só `admin_audit` |

O papel `admin` também dá `admin_settings` (`PATCH /api/settings`, a troca de tokens, a limpeza do cache).

`"roles": {"admin": ["platform"]}` dá a todos os membros do grupo `platform` o papel `admin`.

**As ações** e o que elas protegem:

| Ação | Endereços |
| --- | --- |
| `read_runs` | `/api/runs`, `/api/run` (a análise que vem junto é retirada sem `read_analysis`), `/api/trends` |
| `read_samples` | `/api/run/samples` |
| `read_analysis` | `/api/run/analysis` (JSON) |
| `export` | `/api/run/analysis?format=md` |
| `admin_audit` | `/api/admin/audit` (comparada com o dono do repositório, ou com `_system`) |
| `admin_access` | `/api/admin/access*`: ler e mudar provedores, vínculos e sessões; veja [AUTH.md](AUTH.md) |
| `admin_erasure` | `/api/admin/erasure/*`: ensaiar e fazer o apagamento de uma pessoa, de um repositório ou de uma organização; veja [GOVERNANCE.md](GOVERNANCE.md#data-erasure) |
| `act_github` | `/api/github/*`: rodar de novo, cancelar, disparar, aprovar e fazer merge no GitHub; desligada sem `github.actions.write` (aprovar também precisa de `github.actions.approve`), veja [CONFIG.md](CONFIG.md#github-actions) |
| `share_dashboards` | `PUT` e `DELETE /api/dashboards/{id}`: os quadros que todos no servidor veem (comparada com `_system`, então um vínculo limitado a alguns repositórios não a dá) |

O registro de auditoria também tem decisões sobre `read_source`, para `/api/pr/runs`, `/api/pr/files`, `/api/pr/context` e `/api/run/workflow`. Ela não é uma ação da política: ela acompanha `read_runs`, e é recusada a quem a própria conta no GitHub não deixa ler o repositório.

`/api/stream` leva medições e análises, então precisa de `read_runs`, `read_samples` e `read_analysis` juntas.

**As regras** são avaliadas assim: uma regra combina quando as condições sobre a pessoa, as condições sobre o repositório e a ação combinam todas. Dentro de uma condição, basta um dos valores da lista; entre condições, todas têm de valer.

| Campo | Combina quando |
| --- | --- |
| `id` | Um nome único, escrito no registro de auditoria como a regra que decidiu |
| `effect` | `allow` (permite) ou `deny` (nega) |
| `subject.roles` | A pessoa tem um dos papéis (vindos dos grupos) |
| `subject.groups` | A pessoa está em um dos grupos |
| `subject.not_groups` | A pessoa não está em nenhum dos grupos |
| `subject.email_domains` | O domínio do e-mail conferido é igual a um deles (exato, sem subdomínios) |
| `subject.claims` | Cada claim de texto citado é igual a um dos valores da lista |
| `subject.logins` | O login do GitHub que está ligado, sem diferença de maiúsculas |
| `resource.owners` | O dono do repositório |
| `resource.repos` | Um padrão para o nome do repositório (`path.Match`, em minúsculas: `infra-*`) |
| `resource.topics` | O repositório tem um dos tópicos |
| `resource.visibility` | `public`, `private` ou `internal` |
| `actions` | Em uma regra que permite: as ações dadas (quando a lista falta, as dos `roles` citados). Em uma que nega: as ações recusadas (quando a lista falta, todas) |

A ordem é esta: qualquer `deny` que combina ganha; senão, decide o primeiro `allow` que combina; senão, **a resposta é não**. Uma regra `allow` tem de citar pelo menos um papel, um grupo, um domínio de e-mail, um claim ou um login, então ninguém escreve por acidente uma regra que abre algo para todos. Os atributos do repositório vêm do GitHub, com o token da própria pessoa; quando estão incompletos, uma regra `deny` que depende deles combina, e uma regra `allow` não.

`Decide(Subject, Resource, Action) Decision{Allow, Rule, Reason}` é um único método puro de `*Policy`, que não lê nem escreve nada fora dele; a regra que decidiu (`default-deny` quando não há nenhuma) está sempre preenchida.

### Exemplo 1: só o time de plataforma vê os repositórios de infraestrutura

```json
{
  "version": 1,
  "roles": {"maintainer": ["platform", "engineering"]},
  "rules": [
    {"id": "infra-platform-only", "effect": "deny",
     "subject": {"not_groups": ["platform"]}, "resource": {"repos": ["infra-*", "terraform-*"]}},
    {"id": "engineering", "effect": "allow",
     "subject": {"roles": ["maintainer"]}, "resource": {"owners": ["acme"]}}
  ]
}
```

### Exemplo 2: prestadores de serviço só leem os repositórios com o tópico `public-ci`

```json
{
  "version": 1,
  "rules": [
    {"id": "contractors-public-ci", "effect": "allow",
     "subject": {"groups": ["contractors"]},
     "resource": {"owners": ["acme"], "topics": ["public-ci"]},
     "actions": ["read_runs", "read_samples", "read_analysis"]}
  ]
}
```

Os prestadores não podem exportar, não podem ler nenhum outro repositório e não podem ler a auditoria.

### Exemplo 3: auditores só veem a auditoria

```json
{
  "version": 1,
  "roles": {"auditor": ["auditors"]},
  "rules": [
    {"id": "audit-only", "effect": "allow",
     "subject": {"roles": ["auditor"]}, "resource": {"owners": ["acme"]}}
  ]
}
```

O papel `auditor` dá `admin_audit` e nada mais, então um auditor lê `/api/admin/audit?tenant=acme` e recebe `404` em todos os endereços de execuções.

## O que cada rota exige

Todas as rotas que o servidor do time registra, o que cada uma exige e quem passa. "Sessão" é uma sessão válida, que ainda não venceu e é avaliada de novo com os vínculos em vigor. "Ligada" quer dizer que a pessoa tem um login do GitHub, ou um vínculo com [`without_github`](#people-without-a-github-account), que alcança as três ações de leitura nos repositórios que cita e nada além disso. Quem é recusado vê `404` nas rotas de repositórios e de administração (a rota não conta que existe) e `401` sem uma sessão. Os papéis vêm dos vínculos (`viewer`, `maintainer`, `admin`, `auditor`) ou do mapa `roles` do arquivo de política; um papel com outro nome chega às mesmas ações pelas regras da política.

| Ação | Quem a tem |
| --- | --- |
| `read_runs`, `read_samples`, `read_analysis` | `viewer`, `maintainer`, `admin` |
| `export` | `maintainer`, `admin` |
| `admin_audit` | `auditor`, `admin` |
| `admin_access`, `admin_settings` | `admin` |
| `use_ai` | `maintainer`, `admin` |
| `act_github` | `maintainer`, `admin`; nunca `viewer`, `auditor` nem um token de API, seja qual for o escopo |
| `share_dashboards` | `maintainer`, `admin`; um token de API precisa do escopo `admin` |
| `admin_ai` | `admin` |
| `admin_erasure` | `admin` |

**Uma checagem é também o que abre os dados.** Um pedido ao servidor do time começa sem poder ler nada. Cada checagem desta tabela que deixa passar acrescenta aquele repositório, aquele dono ou o servidor inteiro ao que o pedido alcança, e o armazenamento e o leitor do GitHub App não respondem por mais nada ([Isolamento entre tenants](SECURITY-MODEL.md#tenant-isolation)).

**O alcance por repositório** é o que sobra de quatro checagens, todas feitas em cada pedido: a lista de repositórios permitidos do servidor (`repos`), a permissão de leitura da própria pessoa no GitHub, as regras da política (donos, padrões de nome, tópicos, visibilidade, grupos) e os padrões de repositório dos vínculos da pessoa. Qualquer falha responde `404`. As rotas da auditoria conferem `admin_audit` em cada dono (o dono do repositório e `_system`) e só listam os que a permitem. As rotas gerais de administração (vínculos, revogação, configurações, token de envio, cache, métricas, teste da política, conformidade) e as mudanças nos quadros que todos veem conferem a ação só em `_system`, então um administrador cujos vínculos valem só para os repositórios de uma organização nunca chega a elas; dê o papel sem nenhum padrão em `repos`, ou escreva uma regra que cubra `_system`.

| Rota | Autenticação | Ação | Alcance | Auditoria |
| --- | --- | --- | --- | --- |
| `GET /healthz` | nenhuma | nenhuma | nenhum | não |
| `GET /readyz` | nenhuma | nenhuma | nenhum | não |
| `GET /metrics` | um token de API com o escopo `metrics` ou `ingest` e sem limite de repositórios, ou uma sessão de administrador | `admin_settings` | nenhum | recusas |
| `GET /badge/{owner}/{repo}.svg` | nenhuma | nenhuma | os repositórios que a configuração lista em [`badges`](CONFIG.md#badges); qualquer outro endereço recebe o mesmo `404` | não |
| `GET /card/run/{owner}/{repo}/{id}/{file}`, `/card/pr/{owner}/{repo}/{file}`, `/card/repo/{owner}/{file}`, `/card/mitoshi.png` e as tags no cabeçalho de uma página | nenhuma | nenhuma | nenhum no servidor do time, em que todos mostram o cartão geral e não consultam nada; sem login, os repositórios que o servidor segue ([o cartão de um link](SECURITY-MODEL.md#the-card-of-a-link)) | não |
| `GET /api/config` | sessão opcional | nenhuma | os repositórios listados são os que a pessoa pode ler | não |
| `GET /api/github/budget` | nenhuma; um servidor do time responde sem um número | nenhuma | nenhum | não |
| `GET /api/auth/providers` | nenhuma | nenhuma | nenhum | não |
| `GET /api/runs`, `/api/trends`, `/api/prs`, `/api/prs/page`, `/api/prs/counts`, `/api/pr`, `/api/run/artifacts`, `/api/run/annotations`, `/api/run/diagnosis`, `/api/run/graph` | sessão ligada | `read_runs` | um repositório por pedido | decisões |
| `GET /api/pr/runs`, `/api/pr/files`, `/api/pr/context`, `/api/run/workflow` | sessão ligada | `read_runs`, e a conta da própria pessoa no GitHub lê o repositório (`read_source`) | um repositório por pedido | decisões |
| `GET /api/run` | sessão ligada | `read_runs`; o bloco da análise também precisa de `read_analysis` | um repositório | decisões |
| `GET /api/run/attempts` | sessão ligada | `read_runs` | um repositório | decisões |
| `GET /api/run/samples` | sessão ligada | `read_samples` | um repositório; o job tem de ser da execução | decisões |
| `GET /api/run/tests` | sessão ligada | `read_samples` | um repositório | decisões |
| `GET /api/run/analysis` | sessão ligada | `read_analysis`; `format=md` e `prompt` precisam de `export` | um repositório | decisões |
| `GET /api/run/logs` | sessão ligada | `read_runs` e `export` | um repositório; o job tem de ser da execução | decisões |
| `GET /api/logs/around` | sessão ligada | `read_runs` e `export` | um repositório; onze linhas de um log que o servidor já tem | decisões |
| `GET /api/run/cache` | sessão ligada | `read_runs` | um repositório; as chaves, os tamanhos e os tempos dos caches, nunca outra linha do log | decisões |
| `GET /api/run/e2e`, `/api/run/e2e/timeline` | sessão ligada | `read_runs`; o texto dos grupos de falhas também precisa de `export`, inclusive no CSV | um repositório | decisões |
| `GET /api/run/e2e/test`, `/api/run/e2e/media` | sessão ligada | `read_runs` e `export` | um repositório; o teste ou a mídia tem de ser da execução | decisões; `e2e.download` para cada mídia servida como download (detalhe: o id da execução e o tipo) |
| `GET /api/run/e2e/replay`, `/api/run/e2e/replay/page`, `/frame`, `/source` | sessão ligada | `read_runs` e `export` | um repositório; o teste e o arquivo têm de ser da execução | decisões; `e2e.replay` uma vez para cada replay aberto (detalhe: o id da execução e o tipo) |
| `GET /api/run/e2e/compare`, `/api/pr/e2e` | sessão ligada | `read_runs`; a primeira linha de cada erro também precisa de `export` | um repositório | decisões |
| `GET /api/run/interface`, `/api/run/interface/view`, `/api/run/a11y`, `/api/pr/interface` | sessão ligada | `read_runs`; o que uma ferramenta de acessibilidade disse sobre um elemento também precisa de `export`, inclusive no CSV | um repositório | decisões |
| `GET /api/stream` | sessão ligada | `read_runs`, `read_samples`, `read_analysis` | um repositório; conferido de novo a cada sinal | decisões |
| `GET /api/stream?answers=true` | sessão, nunca um token | `read_runs` no repositório de cada resposta | os endereços das respostas que esta pessoa recebeu, e se elas mudaram; que algo mudou no que ela segue, sem dizer o quê; a sessão é conferida de novo a cada sinal | nenhuma |
| `GET /api/follows` | sessão ligada, nunca um token | `read_runs` | as execuções que esta pessoa segue; cada repositório passa pelas mesmas checagens | decisões |
| `POST /api/follows` | sessão ligada, mesma origem, JSON, nunca um token | `read_runs` | um repositório; só os destinos que quem opera configurou e que o aceitam, e nunca um que abre um incidente | decisões |
| `DELETE /api/follows` | sessão ligada, mesma origem, nunca um token | nenhuma | o que esta pessoa segue, também em um repositório que ela já não pode ler | nenhuma |
| `GET /api/fleet/runs`, `/api/fleet/options`, `/api/overview`, `/api/sync`, `/api/logs`, `/api/findings`, `/api/failures`, `/api/stats`, `/api/queue`, `/api/queue/plan`, `/api/cost`, `/api/cost/window`, `/api/cost/month`, `/api/trends/fleet`, `/api/delivery`, `/api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners`, `/api/tuning/storage`, `/api/tests` | sessão ligada | `read_runs` (e `read_analysis` para os achados e as falhas) | cada repositório passa pelas mesmas checagens | decisões |
| `POST /api/runs/read` | sessão ligada, mesma origem | `read_runs` e `read_analysis` | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/tests/profile`, `/api/tests/history` | sessão ligada | `read_runs` | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/tests/timings` | sessão ligada (ou a de `mitoshi login`, usada como token); ou o token OIDC de um job do Actions, com o verificador de `POST /api/ingest` | `read_runs` para uma sessão; um token não precisa de nenhuma e só abre o repositório do claim `repository` dele | um repositório, obrigatório; uma sessão passa pela checagem de leitura no GitHub da própria pessoa, um token tem de citar o próprio repositório e estar entre os permitidos, senão `404`; só leitura, com um limite de pedidos por repositório | decisões; `timings.oidc` a cada uso de um token (quem age: `github-actions/<repo>`, detalhe: `run=<id>`), `timings.denied` em uma recusa |
| `GET /api/e2e`, `/api/e2e/suites`, `/api/e2e/specs`, `/api/e2e/tests`, `/api/e2e/history` | sessão ligada | `read_runs` | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/e2e/errors`, `/api/e2e/errors/tests` | sessão ligada | `read_runs`; o texto de um erro também precisa de `export` no repositório dele, inclusive no CSV | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/interface` | sessão ligada | `read_runs` | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/flaky`, `/api/flaky/history`, `/api/flaky/quarantine` | sessão ligada | `read_runs` | cada repositório passa pelas mesmas checagens | decisões |
| `PUT` e `DELETE /api/flaky/quarantine` | sessão ligada, mesma origem, JSON | `read_runs` e `admin_settings` no repositório | um repositório | sim, `flaky.quarantine` e `flaky.unquarantine` com a suíte e o teste; falha quando a linha da auditoria não pode ser escrita |
| `GET /api/github/actions` | sessão ligada | `read_runs` e `act_github` (diz `allowed`, e nunca dá erro, para um papel sem ela) | um repositório | não |
| `POST /api/github/runs/rerun`, `/runs/rerun-failed`, `/runs/cancel`, `/workflows/dispatch`, `/pr/approve`, `/pr/merge` | sessão ligada, mesma origem, JSON; desligadas (404) sem `github.actions.write` | `read_runs` e `act_github` no repositório, que tem de ser seguido e legível com o token da própria pessoa no GitHub, mais `push` nele com esse token (para o merge, `maintain` ou `admin`); em um servidor do time, a ação é enviada com o token da própria pessoa | um repositório | sim: `github.rerun`, `github.rerun_failed`, `github.cancel`, `github.dispatch`, `github.pr.approve`, `github.pr.merge`, escritas antes da chamada, depois `.done` ou `.failed`, e `.denied` para uma recusa; não age quando a primeira linha não pode ser escrita |
| `GET /api/dashboards`, `/api/dashboards/{id}` | sessão ligada | nenhuma para os nomes e o arranjo | o repositório de um bloco só é citado para quem tem `read_runs` nele; os dados de um bloco vêm da rota dele | decisões |
| `PUT` e `DELETE /api/dashboards/{id}` | sessão ligada, mesma origem, JSON | `share_dashboards` em `_system` | um repositório novo em um bloco tem de ser um que quem pede pode ler | sim, `dashboard.share`, `dashboard.update` e `dashboard.delete` com hashes; falha quando a linha da auditoria não pode ser escrita |
| `GET /api/alerting`, `/api/setup`, `/api/retention` | sessão | nenhuma | nenhum | não |
| `GET /api/alerting/effect` | sessão ligada | `read_runs`, `read_analysis` | cada repositório passa pelas mesmas checagens | decisões |
| `POST /api/alerting/effect` (uma prévia, nada é salvo) | sessão ligada, origem | `admin_settings` | as execuções passam por `read_runs` e `read_analysis` | recusas |
| `GET /api/alerting/recent`, `/api/panel` | sessão ligada | `read_runs` | cada repositório passa pelas mesmas checagens | decisões |
| `GET /api/extensions` | sessão ligada | `admin_settings` | nenhum | decisões |
| `PATCH /api/extensions/{name}`, `POST /api/extensions/reload`, `POST /api/settings/sinks/{name}/test` | sessão ligada, mesma origem, JSON | `admin_settings` | nenhum | sim, `extension.switch`, `extension.reload` e `settings.sink.test`; falha quando a linha da auditoria não pode ser escrita |
| `GET /api/settings`, `/api/settings/cost`, `/api/settings/orgs`, `/api/integrations`, `/api/integrations/webhooks` | sessão ligada | `admin_settings` | nenhum | decisões |
| `PUT /api/settings/cost` | sessão ligada, mesma origem, JSON | `admin_settings` | nenhum | sim, `settings.update` com hashes; falha quando a linha da auditoria não pode ser escrita |
| `PUT /api/settings/orgs` | sessão ligada, mesma origem, JSON | `admin_settings` | nenhum | sim, `settings.update` com hashes; falha quando a linha da auditoria não pode ser escrita |
| `PATCH /api/settings`, `POST /api/settings/ingest-token/rotate`, `POST /api/settings/cache/clear` | sessão ligada, mesma origem, JSON | `admin_settings` | nenhum | sim, com hashes |
| `GET /api/admin/ai` | sessão ligada | `admin_ai` | um dono (`?tenant=`, que pode faltar quando só um é permitido) | decisões |
| `PUT /api/admin/ai` | sessão ligada, mesma origem, JSON | `admin_ai` | um dono | sim, `ai.settings.update` com hashes; falha quando a linha da auditoria não pode ser escrita |
| `POST /api/assistant/chat` | sessão ligada, mesma origem, JSON | `read_runs` e `use_ai` no repositório da conversa, depois a decisão das regras de IA | o dono da conversa; cada chamada de ferramenta confere o repositório de novo, com a sessão de quem chama | sim: `ai.turn`, `ai.denied`, `ai.budget`, e `mcp.tool_call` / `mcp.read` com `via=assistant` |
| `GET /api/assistant/conversations`, `GET /api/assistant/conversations/{id}` | sessão ligada | `use_ai` em cada dono | só as conversas de quem chama | não |
| `DELETE /api/assistant/conversations/{id}` | sessão ligada, mesma origem | `use_ai` em cada dono, só de quem a criou | uma conversa | sim, `ai.conversation.delete`; falha quando a linha da auditoria não pode ser escrita |
| `GET /api/admin/audit`, `/api/admin/audit/verify` | sessão ligada | `admin_audit` | os donos que a pessoa pode auditar | decisões |
| `GET /api/admin/audit/export` | sessão ligada | `admin_audit` e `export` | os donos que a pessoa pode auditar | sim |
| `GET /api/admin/policy/rules`, `/api/admin/compliance`, `/api/admin/audit/streams` | sessão ligada | `admin_audit` | nenhum | decisões |
| `POST /api/admin/policy/check` | sessão ligada, mesma origem | `admin_audit` | nenhum | sim |
| `GET /api/admin/access`, `/api/admin/access/links`, `/api/admin/access/resolve` | sessão | `admin_access` | nenhum | decisões; o teste de uma pessoa entra na auditoria |
| `PUT /api/admin/access/bindings`, `POST /api/admin/access/revoke` | sessão, mesma origem | `admin_access`; abrir um repositório sem conta no GitHub também precisa que a própria conta do administrador no GitHub o leia | nenhum | sim, com hashes; `access.bindings.refused` |
| `POST /api/admin/access/release` | sessão, mesma origem | `admin_access` | nenhum | sim, `access.release` com o emissor e o identificador; falha quando a linha da auditoria não pode ser escrita |
| `POST /api/ingest/tests` | o token de envio, ou o token OIDC do job no Actions | nenhuma | o mesmo de `POST /api/ingest` | recusas |
| `POST /api/admin/erasure/user`, `/repo`, `/org` | sessão, mesma origem, JSON | `admin_erasure` | nenhum (conferido em `_system`) | sim: `erasure.<scope>.preview` para um ensaio; `.start`, depois `.done` ou `.failed`, para um apagamento de verdade, só com as contagens; se `.start` não pode ser escrita, nada é apagado |
| `POST /api/ingest` | o token de envio, ou o token OIDC do job no Actions | nenhuma | o repositório tem de estar entre os permitidos; com OIDC, ele tem de ser igual ao repositório, à execução e à tentativa do token | recusas |
| `POST /api/integrations/webhooks/setup`, `/verify` | sessão ligada, JSON, origem permitida | `admin_settings` | a lista `repos` (`owner/name` ou um dono permitido) | decisões, `webhook.setup`, `webhook.setup.done`, `webhook.setup.failed`, `webhook.verify` |
| `POST /api/webhook` | assinatura HMAC-SHA256 | nenhuma | só os repositórios permitidos | recusas |
| `POST /api/mcp/report` | o token de envio | nenhuma | nenhum | recusas |
| `GET /scim/v2/ServiceProviderConfig`, `/ResourceTypes`, `/Schemas` | o token do SCIM | nenhuma | nenhum | não |
| `GET`, `POST /scim/v2/Users`, `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Users/{id}` | o token do SCIM | nenhuma | nenhum | toda escrita |
| `GET`, `POST /scim/v2/Groups`, `GET`, `PUT`, `PATCH`, `DELETE /scim/v2/Groups/{id}` | o token do SCIM | nenhuma | nenhum | toda escrita |
| `GET /auth/login`, `/auth/callback`, `/auth/link`, `/auth/link/callback` | nenhuma (o fluxo está preso a um cookie de estado assinado) | nenhuma | nenhum | sim |
| `POST /auth/logout` | sessão, mesma origem ou token | nenhuma | nenhum | sim |
| `GET /auth/logout/continue` | nenhuma (um bilhete de uso único de `POST /auth/logout`, 2 minutos) | nenhuma | nenhum | não |
| `POST /auth/backchannel-logout/{provider}` | um token de saída assinado pelo provedor | nenhuma | nenhum | sim, `logout.provider`; `logout.refused` para um token que não passa na verificação |
| `POST /auth/device/start`, `/auth/device/poll` | nenhuma (login por dispositivo do GitHub, com limite de pedidos) | nenhuma | nenhum | sim |
| `GET /` e os arquivos da página | nenhuma | nenhuma | nenhum | não |

O que a última revisão encontrou, tudo já corrigido: `/api/alerting` respondia sem uma sessão; `/metrics` respondia sem uma credencial; os endereços de configurações, auditoria, política, preparação e retenção confiavam em uma sessão que podia estar velha depois de uma edição dos vínculos; tentativas recusadas e credenciais de máquina erradas não deixavam nada na auditoria; transmissões abertas continuavam depois de a sessão ser revogada.

## Auditoria

Cada decisão sobre a leitura de um repositório (que permite ou que nega) é escrita no armazenamento da auditoria com quem agiu (`<idp subject>/<github login>`), a ação, o repositório como alvo e `allow|deny rule=<id> reason=<text>` como detalhe. Logins, logins que falharam, ligações, ligações recusadas, saídas, a revogação e a troca de sessões, as limpezas por webhook, as remoções pelo SCIM, as leituras da auditoria, cada mudança feita por um administrador e as limpezas da retenção também são escritos. Uma linha escrita durante um pedido termina com `req=<request id> ip=<client address>`; as que são escritas fora de um pedido, como as limpezas da retenção, não têm esse final. As tentativas recusadas também são escritas, com um limite por pessoa ou endereço, para que uma enxurrada não encha o registro: recusas da política, tentativas sem login (`authz.unauthenticated`), repositórios fora da lista de permitidos (`authz.repo-not-allowed`), escritas recusadas por virem de outro site (`csrf.denied`), logins barrados pelo limite (`ratelimit.auth`), pedidos acima dos [limites do servidor](SECURITY-MODEL.md#limits-of-a-request) (`ratelimit.request`) e credenciais de máquina erradas (`ingest.denied`, `webhook.denied`, `mcp.report.denied`, `scim.denied`, `authz.metrics`). `mitoshi_audit_denials_dropped_total` conta os eventos que o limite descartou. Uma escrita que falha na auditoria vai para o log e não segura o pedido.

`GET /api/admin/audit?tenant=<owner>&limit=<n>` (no máximo 500, os mais novos primeiro, em páginas) precisa de `admin_audit` naquele dono; sem `tenant`, devolve os donos que quem chama pode auditar. Quem não tem o direito recebe `404`. Os filtros, a exportação, a corrente de hashes e a verificação dela estão em [GOVERNANCE.md](GOVERNANCE.md). O endereço precisa de uma conta do GitHub ligada, ou de um vínculo com o papel `auditor` e `without_github`.

## Provisionamento por SCIM (opcional)

`identity.scim_token_env`, `identity.scim_token_file` ou `auth.scim` liga um servidor SCIM 2.0 (RFC 7643, RFC 7644) em `/scim/v2`, que serve como aplicativo de provisionamento do Okta ou do Entra ID. Cada pedido leva `Authorization: Bearer <the token>`; ele é comparado em tempo constante com todos os tokens em uso, tem um limite por endereço de quem chama, e nada disso existe quando nenhum token está configurado. As respostas usam `application/scim+json` e o corpo de erro do SCIM (`schemas`, `status`, `scimType`, `detail`).

| Endereço | O que faz |
| --- | --- |
| `GET /ServiceProviderConfig`, `/ResourceTypes`, `/ResourceTypes/{id}`, `/Schemas`, `/Schemas/{id}` | A descoberta: patch e filtros funcionam (no máximo 200 resultados); operações em massa, ordenação, etag e troca de senha, não |
| `POST /Users` | Cria uma pessoa. `userName` é obrigatório e único (sem diferença de maiúsculas, `409 uniqueness`). `active` começa como verdadeiro |
| `GET /Users`, `GET /Users/{id}` | Lista, com `filter`, `startIndex` (a partir de 1) e `count` (no início 100, no máximo 200; `0` devolve só `totalResults`) |
| `PUT /Users/{id}`, `PATCH /Users/{id}` | Troca, ou as operações `add`, `replace` e `remove` como o Okta e o Entra as enviam: com ou sem `path`, `active` como valor lógico ou como o texto `"False"`, `name.givenName`, `emails`, `emails[type eq "work"].value`. Atributos desconhecidos (a extensão enterprise, telefones) são ignorados |
| `DELETE /Users/{id}` | Apaga a pessoa e tira o acesso dela. Um id que o diretório não conhece perde o acesso como identificador ou e-mail do provedor, como antes, e a resposta é `204` |
| `POST`, `GET`, `PUT`, `PATCH`, `DELETE /Groups[/{id}]` | Grupos por `displayName` (único, sem diferença de maiúsculas). `PATCH` acrescenta, tira (`members[value eq "<id>"]`) e troca `members`; um membro tem de ser o id de uma pessoa que existe. `excludedAttributes=members` deixa os membros de fora |

Os filtros aceitam `eq` em `userName`, `externalId`, `id`, `displayName` e `emails.value` (nos grupos: `id`, `externalId`, `displayName`), juntados com `and`; qualquer outra coisa é `400 invalidFilter`.

**Desativar.** Uma pessoa que fica inativa (`active: false` por `PATCH` ou `PUT`, ou criada já inativa) perde todas as sessões, e o login com o nome de usuário, os e-mails, o id externo e os identificadores dela no provedor fica bloqueado por 30 dias, ou até a pessoa ser ativada de novo, o que tira o bloqueio. `DELETE` bloqueia do mesmo jeito e não pode ser desfeito; quando a saída da pessoa ainda pode voltar atrás, desative em vez de apagar.

**De grupos a papéis.** Com `identity.scim_group_roles`, uma pessoa cujo e-mail conferido no login é igual ao `userName` ou a um e-mail de uma pessoa ativa do SCIM em um grupo mapeado recebe aquele papel, com a origem `scim: group=<name>`, ao lado do que os vínculos de `auth.bindings` dão. O diretório só conta para quem entrou no provedor que o preenche (`auth.scim.provider`), então alguém com o mesmo e-mail em outro provedor não recebe nada dele. Uma mudança em uma pessoa ou em um grupo vale no próximo pedido de cada sessão, na hora em todas as réplicas, e em até 5 segundos quando o aviso entre elas se perde; quem já não tem nenhum papel é desconectado.

```json
{
  "identity": {
    "scim_token_env": "MITOSHI_SCIM_TOKEN",
    "scim_group_roles": [
      {"group": "Platform Admins", "role": "admin"},
      {"group": "Engineers", "role": "viewer", "repos": ["acme/*"]}
    ]
  }
}
```

Cada escrita entra na auditoria com `scim` como quem agiu: `scim.user.create`, `scim.user.update`, `scim.user.patch`, `scim.user.delete`, `scim.user.reactivate`, `scim.group.create`, `scim.group.update`, `scim.group.patch`, `scim.group.delete` e `scim.deprovision` (sessões derrubadas); se a escrita na auditoria falha, a resposta é `500`. As pessoas e os grupos provisionados ficam nas tabelas `scim_users`, `scim_groups` e `scim_group_members` (na memória, sem `platform.mode: ha` e um armazenamento Postgres). Quem manda continua sendo o provedor de identidade: ele tem de parar de emitir tokens para a pessoa.

**Okta.** Crie um aplicativo SCIM 2.0 com o endereço base `<public_url>/scim/v2`, o identificador único `userName`, a autenticação por cabeçalho HTTP com o token, e ligue o envio de pessoas novas, de atualizações de perfil, de desativações e de grupos. **Entra ID.** Crie um aplicativo empresarial, ponha o modo de provisionamento em automático, o endereço do tenant em `<public_url>/scim/v2` e o token secreto; os mapeamentos que já vêm prontos funcionam.

## As tentativas de contornar, uma a uma

| Tentativa | Por que falha |
| --- | --- |
| Um parâmetro `repo` forjado: outro dono, outras maiúsculas, `..`, um caminho a mais, NUL, caracteres de padrão | O valor tem de seguir um formato estrito de dono/nome (`.` e `..` são recusados, `400`); a lista de permitidos e a política comparam em minúsculas; um repositório fora de `repos` é `404`; o GitHub é consultado com o token da própria pessoa e recusa o que ela não pode ler; a política roda sobre os atributos que o GitHub devolveu, nunca sobre parâmetros |
| Ler com o token de instalação do App | Um pedido sem uma sessão válida é `401`, seja qual for o cabeçalho `Authorization` que ele leva (token de instalação, token do SCIM, Basic). O próprio servidor só usa o App no lugar de uma pessoa em um repositório que um vínculo com `without_github` cita, para as três ações de leitura, e escreve `via=github-app` no registro de auditoria |
| Ampliar um vínculo que não precisa de conta no GitHub | A forma dele é conferida quando é lido e quando é salvo: o papel `viewer`, nomes completos, um provedor da empresa. O motor da política recusa todas as outras ações e todos os outros repositórios antes de ler as regras, então nem um papel de outro vínculo nem uma regra que permite acrescenta algo a ele |
| Um administrador que abre um repositório que o GitHub recusa a ele | A edição é recusada, e fica no registro de auditoria, a não ser que a própria conta dele no GitHub leia todos os repositórios que ela abre |
| Um cache de permissões velho | Cada entrada vale no máximo 60 s; o cache é esvaziado pelos webhooks `member`, `membership`, `repository` e `installation_repositories`, em uma saída e em uma remoção pelo SCIM. As respostas negativas ficam guardadas pelos mesmos 60 s, e não mais |
| Inventar grupos do provedor | Os grupos só vêm do ID token verificado (assinatura, emissor, audiência, nonce), nunca de um parâmetro, de um cabeçalho ou de um cookie do pedido. O cookie da sessão tem um id sem significado e uma assinatura, e não os grupos; eles ficam no servidor. Quem é tirado de um grupo no provedor mantém os grupos antigos até a sessão acabar (no máximo 12 h, ou `require.max_age_minutes`), até o provedor desconectar a pessoa ou até o SCIM tirar o grupo |
| Um e-mail que ninguém conferiu | O e-mail só entra na política com `email_verified: true` e nunca aparece como um claim comum |
| Trocar o algoritmo da assinatura | Só `RS256` e `ES256` são aceitos; o tipo da chave tem de combinar com o algoritmo; `none` e `HS256` são recusados |
| Fixar uma sessão | Cada login e cada ligação cria um id aleatório novo e nunca aceita um que o navegador trouxe, e um login destrói a sessão que o navegador trouxe; a etapa da ligação está presa à sessão que a começou, então uma volta terminada em outra sessão do navegador é recusada |
| Um login iniciado por outro site, ou um código injetado | A volta precisa do cookie `state` assinado, o estado é de uso único e vence em 10 minutos, o PKCE `S256` prende o código ao navegador que começou o fluxo, e o nonce do ID token é comparado em tempo constante |
| Ligar a conta do GitHub de outra pessoa | A ligação precisa da etapa de login do GitHub daquela conta; um login já ligado a outra pessoa, ou uma pessoa já ligada a outro login, é recusado; `links` fixa os pares conhecidos. Soltar uma ligação não dá a conta a ninguém: a próxima pessoa também precisa entrar nela no GitHub |
| O identificador de outra pessoa em outro provedor | Uma pessoa é o emissor e o identificador juntos, então o mesmo identificador em um segundo provedor é outra pessoa, com a própria ligação |
| Pular a ligação | Todo endereço de repositório responde `403` a uma sessão ainda sem ligação antes de tocar no repositório, e o GitHub não é consultado |
| Um redirecionamento aberto, ou uma descoberta sem HTTPS | Os endereços para onde o servidor redireciona vêm do documento de descoberta, que tem de repetir o emissor configurado e manter o esquema dele em todos os endereços |
| Repetir uma sessão roubada depois de uma saída ou de uma remoção | A sessão é apagada no servidor; o cookie assinado, sozinho, não serve para nada |
| Um login sem o segundo fator que a empresa exige | `require` é conferido nos claims assinados, e não no que foi pedido ao provedor; uma sessão mais fraca que a regra de hoje acaba no próximo pedido dela |
| Um token de saída forjado ou repetido | A assinatura, o emissor, a audiência, o evento e a idade são verificados; uma repetição só encerra sessões que começaram antes dela, e essas já acabaram |
| Desconectar alguém a partir de outra página | `POST /auth/logout` precisa da própria origem do servidor; o bilhete de `GET /auth/logout/continue` é aleatório, de uso único, e só leva ao provedor de onde a sessão veio |
| Atributos do repositório que faltam | A resposta é fechar: uma regra `deny` que depende de tópicos ou da visibilidade combina, uma regra `allow` não |

## Limites conhecidos

- Com `platform.mode: single` (no início), as ligações, as sessões, as sessões MCP, os logins por dispositivo e a lista dos webhooks já vistos ficam na memória: um reinício desconecta todo mundo e esquece as ligações, então fixe os pares importantes com `links` no arquivo de política. Com `platform.mode: ha` tudo isso fica no Postgres e sobrevive a um reinício; veja [AUTH.md](AUTH.md#shared-state-platformmode-ha).
- As mudanças de grupo no provedor valem no próximo login, e não na hora, a não ser que o SCIM as envie. Não há token de renovação.
- Um provedor que não envia avisos de saída (Google, GitLab, JumpCloud, AD FS e GitHub não enviam) não consegue encerrar uma sessão do Mitoshi. Limite a sessão com `require.max_age_minutes`, ou use o SCIM.
- As escritas na auditoria são feitas sem garantia de que cada uma chegue; use o armazenamento Postgres para as garantias de só receber linhas novas que o `SECURITY-MODEL.md` descreve.
