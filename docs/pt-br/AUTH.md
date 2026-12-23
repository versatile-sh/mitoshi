# Login, provedores e vínculos

<!-- description: Os provedores de login, os vínculos que dão papéis às pessoas, sessões e saídas, os tokens de API e o login no terminal do servidor do time. -->

Esta página é sobre quem você é e qual papel recebe. O que um papel pode fazer, e o arquivo de política, estão em [AUTHZ.md](AUTHZ.md). Os endereços HTTP estão em [CONTRACT.md](../CONTRACT.md).

## Dois modos

| Modo | Identidade | Tela de login |
| --- | --- | --- |
| `mitoshi serve` (na sua máquina) | O token do GitHub que o programa já usa para a API (`MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` ou `gh auth token`). O login do GitHub por trás dele é lido uma vez, no início, e aparece no pé do menu | Nenhuma. O token nunca sai do programa, e o servidor só escuta na própria máquina |
| `mitoshi server` (do time) | GitHub OAuth no navegador (PKCE), o login por dispositivo do GitHub no terminal ou qualquer provedor OIDC | Uma página em `/login` com um botão por provedor. Qualquer `401` da API leva o navegador para lá, e o login termina na página que foi pedida |

Quem vê um repositório é sempre quem o vê no GitHub. Todo endereço que cita um repositório (`overview`, `runs`, `run`, `prs`, `pr`, `trends`, `run/logs`, `run/diagnosis`, `run/graph`, `run/analysis`, `run/samples`, `stream`) pergunta ao GitHub, com o token da própria pessoa, se ela consegue lê-lo, e depois pergunta às regras. `GET /api/config` só lista os repositórios que quem chama pode ler, e nenhum para quem não entrou. Com `discover` ligado, a lista também tem os repositórios permitidos que o token da pessoa vê no GitHub ([Servidor do time](guide/06-team-server.md#repository-discovery)).

## Modo simples (sem vínculos)

Com o login do GitHub e sem `policy_file`, `policy` nem `auth.bindings`, ninguém precisa ser ligado a nada. Cada pessoa que entra recebe `access.default_role` (no início `viewer`) e vê exatamente os repositórios de `org` ou `repos` que o token dela no GitHub consegue ler. `access.admins` lista os logins do GitHub que também recebem `admin`.

```yaml
public_url: https://mitoshi.acme.com
org: acme
access:
  default_role: viewer
  admins: [alice]
```

| `default_role` | Efeito |
| --- | --- |
| `viewer` (no início) | Lê execuções, medições e análises |
| `maintainer` | Também exporta, usa o assistente, age no GitHub e muda os quadros que todos veem |
| `none` | Recusa todos, menos os administradores; volta a negar tudo |

A leitura no GitHub é o teto em qualquer caso. O modo simples se desliga assim que há um arquivo de política, regras na própria configuração, vínculos, um provedor OIDC ou `identity.provider: oidc`; com eles vale que, sem uma regra, a resposta é não, como abaixo. Os papéis do modo simples ficam na sessão desde o login; mudar `access` precisa de um reinício. `mitoshi access explain --config <file> --user <login> --repo <owner/name>` imprime o veredito e a regra que decidiu.

## Provedores

```json
{
  "github": {"client_id": "Iv1.abc", "client_secret_env": "MITOSHI_GITHUB_SECRET"},
  "auth": {
    "providers": [
      {"kind": "github"},
      {"id": "okta", "kind": "okta", "tenant": "acme.okta.com", "client_id": "0oa1", "client_secret_env": "MITOSHI_OKTA_SECRET"},
      {"id": "entra", "kind": "entra", "tenant": "11111111-2222-3333-4444-555555555555", "client_id": "c3", "client_secret_env": "MITOSHI_ENTRA_SECRET"},
      {"id": "corp", "kind": "oidc", "issuer": "https://idp.acme.com", "client_id": "mitoshi", "client_secret_env": "MITOSHI_CORP_SECRET", "groups_claim": "roles", "display_name": "Acme SSO"}
    ]
  }
}
```

Vários provedores podem estar ligados ao mesmo tempo. A página de login os lista como botões, na ordem da configuração. Os campos exatos para preencher em cada provedor estão em [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md), e `mitoshi auth check --config <file>` testa tudo isso antes que alguém entre.

| Campo | Significado |
| --- | --- |
| `id` | De 1 a 32 letras de `a-z 0-9 -`. No início é o tipo. `github` e `idp` são reservados para o provedor do GitHub e para o bloco antigo `identity` |
| `kind` | `github`, `oidc` ou um modelo pronto: `okta`, `keycloak`, `entra`, `google`, `auth0`, `ping`, `onelogin`, `jumpcloud`, `authentik`, `zitadel`, `gitlab`, `cognito`, `adfs` |
| `issuer` | O emissor, em HTTPS. Obrigatório para `oidc`; em um modelo pronto ele vem de `tenant`, se você não o definir |
| `tenant` | O dado de que o modelo pronto precisa, que [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) mostra para cada um. No `entra`, o id do tenant; `common`, `organizations` e `consumers` são recusados |
| `client_id` | O cliente confidencial no provedor |
| `client_secret_env` ou `client_secret_file` | Um dos dois. O primeiro é o **nome** de uma variável de ambiente; um valor que não é um nome de variável em maiúsculas é recusado no início. O segundo é o caminho de um arquivo, lido de novo segundos depois de uma mudança, então um segredo novo não precisa de reinício |
| `scopes` | Tem de conter `openid`. No início `openid email profile`, mais o que o modelo pronto precisa |
| `groups_claim` | O claim com os grupos, uma lista ou um texto. No início `groups`, ou o que o modelo pronto envia. Um nome que não está no token é lido como um caminho com pontos: `realm_access.roles` |
| `display_name` | O texto do botão. No início, o nome do produto |
| `require` | O nível de login que este servidor exige, veja [abaixo](#a-second-factor) |
| `logout` | `mitoshi` (no início) ou `provider`: encerra também a sessão no provedor, veja [abaixo](#sign-out) |

Um modelo pronto só preenche os valores do início; todo campo pode ser trocado. Ele é um conjunto de dados sobre o único cliente OpenID Connect, nunca um código próprio. O Google não envia grupos, então ligue as pessoas do Google por `email_domain`. O Entra não envia `email_verified` na maioria dos tenants, então ligue as pessoas do Entra por grupos.

A entrada `github` tira o aplicativo OAuth da seção `github` do topo e só aceita `id`, `kind`, `display_name` e outros `scopes`. Sem `auth.providers` o servidor se comporta como antes: o GitHub, ou o único provedor de `identity`. Usar `auth.providers` junto com `identity.provider: "oidc"` é recusado.

Todo provedor OIDC precisa de dois endereços de volta registrados: `<public_url>/auth/callback/<id>` no provedor e `<public_url>/auth/link/callback` no aplicativo OAuth do GitHub, porque uma sessão OIDC tem de ser ligada a um login do GitHub antes que qualquer repositório seja mostrado ([AUTHZ.md](AUTHZ.md#sign-in-and-link)). O próprio GitHub usa `<public_url>/auth/callback`.

### A checagem

`mitoshi auth check --config server.yaml` lê a configuração como o servidor lê e testa cada provedor: o segredo, a descoberta e o emissor dela, o relógio, as chaves, o cliente, o endereço de volta, os escopos, os claims, o nível, a saída e os papéis, e no fim as chaves dos tokens com que os jobs enviam as medições. Ela diz o que consertar, imprime os endereços para registrar e nunca conecta ninguém nem imprime um segredo. Termina com 0 quando tudo está pronto, com 1 quando há algo para consertar e com 2 quando a configuração não carrega; `--provider <id>` testa um, e `--json` imprime o resultado como dados.

Para testar o cliente, ela envia um código inventado ao endereço de tokens. Um provedor que responde `invalid_grant` conhece o cliente e o segredo dele; um que responde `invalid_client` não conhece.

### Um segundo fator

Com `require`, o servidor recusa um login que não foi forte o bastante, seja o que for que o provedor deixou passar:

```yaml
auth:
  providers:
    - kind: okta
      tenant: acme.okta.com
      client_id: 0oa1example
      client_secret_env: MITOSHI_OKTA_SECRET
      require:
        amr: [mfa, hwk]
        max_age_minutes: 480
```

| Campo | Significado |
| --- | --- |
| `require.acr` | O claim `acr` tem de ser um destes. Os valores também são pedidos com `acr_values` |
| `require.amr` | O claim `amr` tem de conter um destes |
| `require.max_age_minutes` | A pessoa entrou no provedor há no máximo esse tempo, de 1 a 720. Ele é pedido com `max_age` e também limita a sessão |

Os três são conferidos no ID token já verificado, no login. Uma sessão também guarda o nível dela: quando a configuração pede mais do que uma sessão tem, o próximo pedido dessa sessão a encerra. Um provedor que não envia nenhum dos dois claims falha em todos os logins, e a checagem diz isso antes.

### Quando um login é recusado

O navegador volta para `/login?error=<error>&reason=<reason>&provider=<id>&request=<request id>`. A página diz em palavras simples o que aconteceu, e o id do pedido é o mesmo do log do servidor e do registro de auditoria, onde a linha tem o detalhe para quem opera (o erro do provedor, os dois emissores, o claim que falta). Nada do texto do provedor chega à página.

| `reason` | O que olhar |
| --- | --- |
| `provider_unreachable` | O servidor não alcança o provedor: DNS, proxy, certificado |
| `issuer_mismatch` | `issuer` não é o texto com que o provedor chama a si mesmo |
| `client_refused` | O id do cliente ou o segredo |
| `code_refused` | O endereço de volta, ou um código usado duas vezes |
| `token_invalid`, `nonce_mismatch` | O ID token não passa na verificação; o log diz qual parte |
| `token_expired` | O relógio de uma das duas máquinas |
| `auth_time_missing` | O provedor não envia `auth_time`; veja a seção dele em [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) |
| `sign_in_too_old`, `level_too_low` | A regra de `require` |
| `provider_denied` | O provedor recusou a pessoa, em geral porque o aplicativo não foi dado a ela |
| `sign_in_expired` | A pessoa levou mais de 10 minutos ou voltou em outro navegador |
| `account_blocked` | O SCIM ou um administrador removeu a pessoa |
| `github_refused` | O GitHub não terminou: a pessoa cancelou lá, ou o GitHub não aceitou o código ou não respondeu |
| `session_not_stored` | O banco não aceitou o login, a ligação ou a sessão |
| `github_account_taken` | A conta do GitHub está ligada a outra pessoa, ou à mesma antes de o provedor dar a ela um id novo |
| `another_github_account` | A pessoa está ligada a outra conta do GitHub |
| `github_account_pinned` | `links`, no [arquivo de política](AUTHZ.md#policy-file), cita outra conta do GitHub para a pessoa |

A etapa no GitHub que vem depois de um login da empresa é recusada com `error=link_refused` e um destes motivos, ou com `error=no_access` quando nenhum vínculo combina com a conta do GitHub; uma conta sem acesso não é ligada. O registro de auditoria tem isso como `link.refused`, com o identificador da pessoa, a conta do GitHub como alvo e o motivo. Depois de uma recusa, a página de login oferece escolher outra conta, e o GitHub então pergunta qual.

Os três motivos sobre uma conta vêm da [ligação](AUTHZ.md#sign-in-and-link) entre uma pessoa e uma conta do GitHub, que é de uma para uma. Uma pessoa é o endereço do emissor junto com o identificador dela ali. Todos recebem um identificador novo quando um realm é importado de novo, e um emissor novo quando o provedor muda de endereço ou a empresa muda de provedor. Eles são então recusados com `github_account_taken` até a ligação antiga ser solta.

### Soltar uma conta do GitHub

**Settings, Access, Linked GitHub accounts** mostra quem tem qual conta, e **Release** (soltar) tira uma ligação. Em um terminal dá para fazer isso para um provedor inteiro de uma vez:

```sh
mitoshi access release --config server.yaml --user ada
mitoshi access release --config server.yaml --provider okta --apply
mitoshi access release --config server.yaml --provider https://old.example.com/realms/acme --apply
```

`--provider` recebe o id de um provedor ou o endereço de um emissor, então as ligações de um provedor que já não está na configuração também são encontradas. Sem `--apply` o comando lista as ligações e não muda nada.

Soltar encerra as sessões e os tokens de API pessoais da conta, e o próximo login pede de novo uma conta do GitHub. Ninguém ganha com isso uma conta que não é sua: ligar continua precisando do login daquela conta no GitHub. Cada vez entra no registro de auditoria como `access.release`, com o emissor e o identificador; no comando, quem age aparece como `operator`.

O comando precisa de `platform.mode: ha`, e os servidores no ar encerram as sessões em até 5 segundos. Com `platform.mode: single` as ligações ficam na memória do servidor: solte-as na página, ou reinicie o servidor, o que solta todas.

## Vínculos

Um vínculo dá um papel a todos que cumprem uma condição em um provedor.

```json
{
  "auth": {
    "bindings": [
      {"provider": "github", "github_team": "acme/platform", "role": "admin"},
      {"provider": "github", "github_org": "acme", "role": "viewer"},
      {"provider": "okta", "group": "engineering", "role": "maintainer", "repos": "acme/*"},
      {"provider": "google", "email_domain": "acme.com", "role": "viewer", "repos": ["acme/web", "infra-*"]}
    ],
    "bindings_file": "/var/lib/mitoshi/bindings.json"
  }
}
```

| Campo | Significado |
| --- | --- |
| `provider` | O id de um provedor |
| exatamente um de `group`, `github_team`, `github_org`, `email_domain` | `group`: um grupo do provedor, exato, com maiúsculas e minúsculas, do token ou do SCIM. `github_team`: `org/team-slug`, sem diferença de maiúsculas. `github_org`: o login da organização. `email_domain`: o domínio exato de um e-mail **conferido**; os e-mails do GitHub nunca contam como conferidos |
| `role` | `viewer`, `maintainer`, `admin` ou `auditor` ([AUTHZ.md](AUTHZ.md#policy-file)) |
| `repos` | Um padrão ou uma lista de padrões, se você quiser. Com uma `/` ele é comparado com `owner/name`; sem ela, só com o nome. De fora, vale para todos os repositórios |
| `without_github` | `true` abre os repositórios para quem não tem conta no GitHub, só para leitura, através do GitHub App. Começa desligado. Precisa de `group` ou `email_domain`, do papel `viewer` e de `owner/name` completos em `repos`, ou do papel `auditor` e de nenhum `repos`. As regras e os riscos: [AUTHZ.md](AUTHZ.md#people-without-a-github-account) |

As regras:

- Uma pessoa recebe os papéis de **todos** os vínculos que combinam. O mais alto entre viewer, maintainer e admin aparece como o papel dela; `auditor` fica à parte.
- Sem nenhum que combine, não há acesso: o login é recusado com `no_access` e entra na auditoria como `login.denied`. A resposta, quando nada diz o contrário, continua sendo não.
- Os times e as organizações do GitHub são lidos com o token da própria pessoa (`read:org` é pedido automaticamente quando há vínculos).
- Com o id de cliente de um GitHub App (`Iv1.`), `scope` é ignorado: os vínculos por time precisam que o App possa ler Members da organização, e os por organização, que ele possa ler Organization.
- Um vínculo de um provedor OIDC com `github_team` ou `github_org` é avaliado depois da ligação com o GitHub, então a pessoa passa primeiro pelo login do provedor e é recusada na ligação quando nada combina.
- Os vínculos alimentam o mesmo motor de [AUTHZ.md](AUTHZ.md): eles viram os papéis da pessoa. Com um `policy_file`, quem decide são as regras dele (escreva regras com `subject.roles`, e qualquer regra que nega ganha). Com vínculos e sem arquivo de política, cada papel simplesmente permite as ações dele em todos os repositórios que o vínculo cobre.
- A leitura no GitHub continua sendo necessária para cada repositório. Um vínculo nunca abre um repositório que o GitHub esconde daquela pessoa, a não ser quando diz `without_github` e cita o repositório.

### Como uma sessão é renovada

Os vínculos são avaliados no login e de novo, no máximo a cada 5 minutos, no próximo pedido, e na hora quando um administrador os edita. Uma renovação lê de novo as organizações e os times do GitHub com o token guardado e refaz todos os vínculos:

| Resultado | O que acontece |
| --- | --- |
| Ainda combina | A sessão continua com os papéis novos |
| Nenhum vínculo combina mais | A sessão é encerrada, o cache de permissões da pessoa é esvaziado, e `session.revoked` entra na auditoria; o próximo pedido é `401` |
| O GitHub diz que o token não vale mais (`401`) | O mesmo |
| O GitHub está fora do ar ou no limite | A sessão mantém os grupos que tinha por mais um intervalo; os vínculos editados nesse meio-tempo ainda valem para ela |

Uma mudança de grupo em um provedor OIDC só vale no próximo login no provedor (no máximo 12 h, ou `require.max_age_minutes`), ou na hora por SCIM ([AUTHZ.md](AUTHZ.md#scim-provisioning-optional)). Uma mudança em um vínculo, em uma pessoa do SCIM ou em um grupo do SCIM alcança cada sessão no próximo pedido dela: na hora na réplica que recebeu a mudança, na hora nas outras pelo aviso, e em até 5 segundos quando o aviso se perde.

### A duração de uma sessão, a troca do identificador e a saída

```json
{
  "session": {"ttl_minutes": 480, "idle_minutes": 30}
}
```

| Opção | Significado |
| --- | --- |
| `session.ttl_minutes` | A duração máxima de uma sessão, de 5 a 10080 minutos. No início 720 (12 horas). Uma sessão OIDC também nunca dura mais que a hora do login no provedor mais 12 horas |
| `session.idle_minutes` | Uma sessão sem nenhum pedido por esse tempo acaba. No início 0 (desligado). Não pode passar de `ttl_minutes` |

Um login sempre cria um identificador novo de sessão e destrói a sessão que o navegador trouxe. Quando uma renovação muda os papéis da pessoa (um vínculo editado, uma mudança de time), o identificador é trocado, e o cookie novo vai naquela resposta; o antigo ainda funciona por 2 minutos, para que terminem os pedidos já em andamento, e depois morre. As sessões usadas como token (o terminal) mantêm o identificador. `POST /auth/logout`, uma revogação por um administrador, uma saída no provedor, uma remoção por SCIM e a perda de um grupo apagam a sessão no servidor; as transmissões ao vivo abertas acabam no próximo sinal delas.

Com HTTPS (`public_url` com `https`, ou `tls_cert`), os cookies se chamam `__Host-mitoshi_session` e `__Host-mitoshi_oauth`. O navegador só aceita um cookie com esse prefixo do próprio host; assim, outro site do mesmo domínio, `wiki.example.com` ao lado de `mitoshi.example.com`, não consegue plantar uma sessão nem começar um login no navegador de um colega. Sem HTTPS os nomes são `mitoshi_session` e `mitoshi_oauth`, porque ali o navegador recusa o prefixo.

A atualização que trouxe o prefixo não desconecta ninguém. Uma sessão de antes dela ainda vale com o nome simples, e a primeira resposta entrega ao navegador a mesma sessão com o nome novo. Nada mais vale ali: o identificador de uma sessão que começou com o prefixo leva uma marca e é recusado com o nome simples, e dois cookies com esse nome também são, porque este servidor só cria um. O nome simples acaba com a última sessão de antes da atualização, no máximo depois de `session.ttl_minutes`. Até lá, outro site do domínio ainda poderia plantar uma sessão que alguém começou aqui antes da atualização; quem não pode esperar põe uma chave nova sozinha em `session_key_file`, o que encerra todas as sessões de uma vez e, com `platform.mode: ha`, também os tokens de API pessoais.

### Sair

| Quem sai | O que acontece |
| --- | --- |
| A pessoa, no Mitoshi | A sessão acaba no servidor. Com `logout: provider` a resposta também traz `redirect`, e o navegador segue para a saída do provedor e volta para `<public_url>/` |
| A pessoa ou um administrador, no provedor | O provedor envia um token de saída assinado para `<public_url>/auth/backchannel-logout/<id>` ([Back-Channel Logout 1.0](https://openid.net/specs/openid-connect-backchannel-1_0.html)). Todas as sessões vindas daquela sessão do provedor acabam, em todas as réplicas; um token sem `sid` encerra todas as sessões da pessoa naquele provedor |

O token de saída é conferido com o mesmo rigor de um ID token: assinatura, emissor, audiência, validade, o evento de saída, nenhum `nonce`. Ele só encerra sessões que começaram antes dele. O endereço responde `400` a qualquer outra coisa, escreve `logout.refused` no registro de auditoria e aceita até 50 pedidos por segundo por endereço de rede, para que um provedor que desconecta a empresa inteira não seja barrado.

`logout: provider` precisa de um `end_session_endpoint` no documento de descoberta. O endereço do provedor leva o ID token como dica, então o navegador recebe no lugar dele um bilhete de uso único para `GET /auth/logout/continue`, e nenhum script da página chega a ver o token. Um token de API não é uma sessão do provedor: ele fica até ser revogado ou até o SCIM remover a pessoa.

### Estado dividido (`platform.mode: ha`)

`platform.mode: single` (no início) guarda no processo as sessões, os logins em andamento, as ligações de identidade, as marcas de revogação, as sessões MCP, os logins por dispositivo e a lista das entregas de webhook já vistas. `platform.mode: ha` precisa de um `postgres://` e guarda tudo isso no Postgres (migração `0012_identity_state.sql`, com segurança por linha obrigatória, só para o próprio sistema), então um reinício não desconecta ninguém e várias réplicas servem as mesmas sessões.

- Os identificadores ficam guardados como hashes SHA-256. O token do GitHub e a dica para uma saída no provedor são fechados com AES-256-GCM, com uma chave derivada (HKDF) da chave de sessão e presa à linha. Nenhum token nem identificador de sessão está em texto claro em uma tabela.
- Uma réplica guarda uma sessão na memória por no máximo 5 segundos. Uma saída, uma revogação por um administrador, uma remoção por SCIM, a perda de um grupo e uma mudança de papel apagam ou trocam a linha e publicam o identificador entre as réplicas (eventos `state.*`, só o hash do identificador, sempre uma dica): as outras o esquecem na hora, e quando o aviso se perde vale aquele limite, então uma sessão revogada ainda funciona por no máximo 5 segundos em outra réplica.
- As marcas de revogação sempre são escritas: uma revogação por um administrador guarda a pessoa por 10 minutos, uma remoção ou desativação por SCIM, por 30 dias, e reativar a pessoa as tira; um login confere o identificador e o e-mail em minúsculas.
- Se a renovação dos grupos falha com qualquer coisa que não seja `401`, a sessão mantém os que tinha, a próxima tentativa é 30 segundos depois, e depois de 30 minutos sem uma renovação que dê certo a sessão é encerrada.
- Uma falha do banco ao carregar uma sessão ou uma marca de revogação fecha o acesso (`401`/`503`); só a lista de webhooks já vistos deixa passar, porque o GitHub entrega de novo.
- O limite de sessões MCP (256) é imposto no SQL, com uma trava; as consultas do login por dispositivo passam por uma única atualização atômica, então as réplicas nunca consultam o GitHub duas vezes no mesmo intervalo. Em cada réplica, uma limpeza tira as linhas vencidas a cada minuto.

Todo pedido que muda algo e leva o cookie da sessão tem de vir da própria origem do servidor; um pedido sem um cabeçalho `Origin` igual é recusado com `403` e entra na auditoria como `csrf.denied`. Os endereços de login aceitam até 2 pedidos por segundo por endereço de rede (até 60 de uma vez); todos os outros têm os [limites de um pedido](SECURITY-MODEL.md#limits-of-a-request).

### Chaves que mudam

| Chave | Como mudar |
| --- | --- |
| Chave de sessão, `session_key_file` | Uma chave por linha, com 32 bytes ou mais. A **primeira** assina os cookies e fecha os tokens; todas ainda conferem e abrem. Ponha a chave nova na primeira linha, deixe a antiga abaixo dela por um dia, ou por `session.ttl_minutes` quando esse prazo é maior, e depois tire-a. O arquivo é lido de novo em segundos, em toda réplica que o monta: ninguém é desconectado e nada reinicia. Com Postgres, o servidor passa em minutos para a chave nova tudo o que a antiga fechou, então um token de API pessoal que ninguém usou nesse tempo também continua |
| Chave de sessão, `session_key_env` | A chave antiga vai para a variável que `platform.session_key_previous_env` indica. Precisa de um reinício |
| Segredo do cliente, `client_secret_file`, `github.client_secret_file` | Escreva o segredo novo no arquivo. Ele vale a partir do próximo login |
| Token do SCIM, `scim_token_file` ou `auth.scim.token_file` | Um token por linha. Acrescente o novo, mude o provedor e depois tire o antigo |

Um arquivo que ficou vazio, curto demais ou ilegível não é aceito: o último valor bom continua em uso, e um aviso entra no log, sem o conteúdo.

### Editar os vínculos

Os administradores editam os vínculos em **Settings, Access** (`/settings/access`) ou por `PUT /api/admin/access/bindings`. A página mostra as pessoas conectadas com o papel e o vínculo que o deu, os vínculos como linhas que se mudam no lugar e são salvas juntas, as contas de serviço e os tokens, e os provedores. **Check a person** (conferir uma pessoa) recebe um login, um e-mail conferido, grupos, times ou organizações (e um repositório) e diz quem receberia o quê, sem conectar ninguém. Salvar indica a versão dos vínculos que a página leu; quando outra pessoa salvou nesse meio-tempo, é recusado, e a página mostra os vínculos dela e mantém a sua edição.

`auth.bindings_file` faz as edições sobreviverem a um reinício: o servidor escreve o arquivo de uma vez só, com o modo `0600`, e quando ele existe vale no lugar de `auth.bindings`. Sem ele, as edições duram até o processo reiniciar. Cada escrita entra na auditoria (`access.bindings.replace`, `access.revoke`, `access.resolve`), precisa da ação `admin_access` (o papel `admin`), é recusada com `403` sem um cabeçalho `Origin` da mesma origem e com `409` quando tiraria o próprio vínculo de administrador de quem edita. Uma edição que abre um repositório com `without_github` é recusada com `403` quando a conta do administrador no GitHub não lê esse repositório, e com `400` quando o servidor não tem um GitHub App ou a edição abre mais de 100 repositórios.

## Tokens de API

Uma pessoa ou uma automação pode chamar a API sem um navegador com um token que começa com `mts_`. Os tokens existem no servidor do time, em **Settings, Tokens** (os seus) e em **Settings, Access** (todos, e as contas de serviço), e nos endereços abaixo.

| Propriedade | Regra |
| --- | --- |
| Segredo | 32 bytes aleatórios depois do prefixo `mts_`, mostrados uma vez, na criação. Só o SHA-256 dele é guardado, então uma cópia do banco não pode ser usada; os 256 bits aleatórios dispensam um segredo a mais no hash. Os 4 últimos caracteres ficam como dica |
| Escopos | `read` vê execuções, medições e análises e nunca escreve. `ingest` envia dados do sampler e não lê nenhuma execução. `metrics` lê `/metrics` e nada mais, para um sistema de monitoramento. `admin` alcança todas as ações que o papel do dono permite, também as que escrevem |
| Repositórios | Uma lista de limites `owner/name` ou `owner/*`, se você quiser, aplicada a cada chamada e aos envios |
| Validade | Obrigatória. No início são 90 dias (`tokens.default_days`), e o teto é de 365 dias (`tokens.max_days`, no máximo 3650). Um token nunca pode ser prolongado |
| Dono | Uma pessoa conectada ou uma conta de serviço. Um dono tem no máximo 50 tokens ativos |
| Auditoria | `token.create`, `token.revoke` e `token.denied` (desconhecido, malformado, revogado, vencido, sem dono, fora do escopo, fora do repositório; a recusa de um token conhecido cita o id e o dono, nunca o segredo), mais `serviceaccount.create`, `.update`, `.delete`. Toda outra linha feita com um token traz `via=token token=<id>`. Um uso que dá certo não é um evento; `last_used_at` é escrito no máximo uma vez por minuto |

O que um token pode fazer é o menor de três: os escopos dele, o papel do dono e o que o GitHub deixa o dono ler. Um token `read` de um administrador não consegue mudar configurações; um token `admin` de um viewer não consegue ler o registro de auditoria. Um token não consegue administrar tokens nem contas de serviço, em nenhum endereço abaixo, então um token vazado, mesmo um `admin`, não consegue criar nem revogar outro.

Um token pessoal é uma cópia de longa duração da sessão que o criou: ele leva o token do GitHub do dono e é renovado como uma sessão (os grupos a cada poucos minutos, os vínculos a cada mudança). Ele morre quando o dono perde todos os vínculos, quando o GitHub revoga o token dele, em uma remoção por SCIM (desativar ou apagar) ou em uma revogação de sessão por um administrador, e quando vence. Essas duas também marcam na hora todos os tokens do dono como revogados, com `token.revoke` e `reason=owner_deprovisioned` na auditoria, e o envio com um token pessoal precisa da sessão viva do dono, então a perda do acesso também encerra os envios. Com `platform.mode: single` as sessões vivem na memória, então um reinício encerra todos os tokens pessoais; use `platform.mode: ha` para tokens que precisam sobreviver a reinícios, ou uma conta de serviço.

```text
$ curl -H "Authorization: Bearer mts_..." https://mitoshi.acme.com/api/runs?repo=acme/web
```

| Endereço | O que faz |
| --- | --- |
| `POST /api/tokens` | Cria um token seu: `{"name","scopes":["read"],"repos":["acme/*"],"expires_in_days":30}`. A resposta traz o `secret` uma vez |
| `GET /api/tokens` | Os seus tokens com o último uso e o estado, e os limites |
| `DELETE /api/tokens/{id}` | Revoga um dos seus tokens |
| `GET /api/admin/tokens`, `DELETE /api/admin/tokens/{id}` | Administradores (`admin_access`): lista ou revoga qualquer token |

Esses e os das contas de serviço, abaixo, precisam de uma sessão (o cookie ou o login no terminal), nunca de um token.

### Contas de serviço

Uma conta de serviço é uma identidade que não é uma pessoa, com um dos papéis prontos e, se você quiser, limites de repositório, e sem login no GitHub: serve para a automação que tem de durar mais que qualquer pessoa. Os tokens dela agem com esse papel, limitados pelos próprios escopos e repositórios, e as regras decidem como para qualquer papel (uma regra tem de dar o papel). O papel da conta é lido de novo em cada chamada, então mudá-lo alcança na hora os tokens em uso. Apagar a conta revoga os tokens dela.

| Endereço (administradores, `admin_access`) | O que faz |
| --- | --- |
| `GET /api/admin/service-accounts` | Lista as contas |
| `PUT /api/admin/service-accounts/{name}` | Cria ou atualiza: `{"role":"viewer","repos":["acme/*"],"description":"nightly report"}`; os nomes têm letras minúsculas, dígitos, `-` e `_` |
| `DELETE /api/admin/service-accounts/{name}` | Apaga a conta e revoga os tokens dela |
| `POST /api/admin/service-accounts/{name}/tokens` | Cria um token para a conta; a resposta traz o `secret` uma vez |

### Envio de medições

Um token `ingest` funciona em `POST /api/ingest`, `POST /api/mcp/report` e `/metrics` (um token com limites de repositório é recusado nos dois últimos, que não têm um repositório). Um servidor do time não tem um token de envio dividido: os jobs enviam as medições com o próprio [token OIDC](guide/12-security-and-verification.md) ou com um token de API desse escopo. O envio não é uma ação das regras, então um token de envio não precisa de um papel: o escopo e os limites de repositório são tudo o que ele pode.

```json
{
  "tokens": {"default_days": 90, "max_days": 365}
}
```

As duas chaves são opcionais; zero mantém o valor de fábrica. Os tokens ficam no armazenamento (a memória, `.tokens/tokens.json` do armazenamento em arquivos, ou as tabelas `api_tokens` e `service_accounts` do Postgres, migração `0024_api_tokens.sql`, só para o próprio sistema).

## Login no terminal

```text
$ mitoshi login --server https://mitoshi.acme.com
Open https://github.com/login/device and enter the code: WDJB-MJHT
signed in to https://mitoshi.acme.com as alice
```

O comando roda o login por dispositivo do GitHub através do servidor do time. Ele só existe quando o GitHub é uma das formas de login daquele servidor; com um servidor só de OIDC ele responde `404`, para que ninguém pule o provedor de identidade. O servidor fica com o código do dispositivo e com o token do GitHub; o terminal recebe só um valor de sessão assinado, que vale até o limite de sessão do servidor (12 h), e o guarda em `$XDG_CONFIG_HOME/mitoshi/keyring/<server>.json` (`~/.config/...` quando a variável não existe), a pasta com `0700` e o arquivo com `0600`. Um arquivo que outras pessoas conseguem ler é recusado. A sessão é enviada como `Authorization: Bearer <session>`. `--server` começa com o valor de `MITOSHI_SERVER`, tem de ser `https` (`http` simples só na própria máquina), e o aplicativo OAuth do GitHub precisa ter o login por dispositivo ligado. Valem os mesmos vínculos: uma pessoa sem nenhum que combine é avisada disso e não recebe uma sessão.

## Notas sobre ameaças

- O token do GitHub de uma pessoa nunca chega ao navegador nem à linha de comando; só a sessão assinada chega.
- Uma sessão não leva nenhum grupo ou papel que um cliente possa editar: os papéis vivem no servidor e são resolvidos de novo.
- O login por dispositivo tem um limite por endereço de rede, uma consulta mais rápida que o intervalo recebe `slow_down` sem chamar o GitHub, e os identificadores não podem ser adivinhados, valem uma vez e vencem com o código do dispositivo.
- `GET /api/auth/providers` é público de propósito e só lista o id, o tipo, o texto e o caminho.
- Um redirecionamento que um provedor responde no endereço de tokens nunca é seguido, e uma chave com menos de 2048 bits ou marcada para cifrar não é usada, então nem o segredo do cliente nem um token forjado passam por um provedor mal configurado.
- O segredo de um token nunca entra em um log, na auditoria nem no armazenamento, só o SHA-256 dele; a API nunca o devolve depois da criação.
- `email_domain` nunca combina com um e-mail que não foi conferido, então um perfil do GitHub não consegue se passar pelo domínio de uma empresa.
