# Servidor do time

<!-- description: Um servidor do Mitoshi para o time: o arquivo de configuração, onde os dados ficam, o GitHub App com os seus direitos e quem vê o quê. -->

`mitoshi server --config config.yaml` (ou `.json`) roda uma instância só para o time inteiro. O começo mais rápido é o [modo simples](20-quick-start-team.md#the-short-way-simple-mode): `public_url`, `org` e `mitoshi server --config <file> --setup`. O servidor recebe os webhooks do GitHub (os avisos que o GitHub envia quando algo acontece), age como um GitHub App só de leitura, guarda o histórico, conecta as pessoas, confere o acesso por repositório e escreve cada entrada e cada ação administrativa em um registro de auditoria. Os samplers, os programas que medem a máquina dentro dos jobs, enviam para ele com o token OIDC do próprio job, então nenhum segredo dividido fica em um workflow.

A referência completa, com todos os comandos, é o [DEPLOY.md](../DEPLOY.md). Esta página é o caminho curto.

## O arquivo de configuração

```json
{
  "listen": ":7788",
  "public_url": "https://actions.example.org",
  "trusted_proxies": ["10.0.0.0/8"],
  "store": "postgres://mitoshi_owner@postgres:5432/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app",
  "repos": ["example-org/example-repo"],
  "retention_days": { "samples": 30, "analyses": 365 },
  "github": {
    "api_url": "https://api.github.com",
    "app_id": 123456,
    "private_key_file": "/run/secrets/github-app.pem",
    "installation_id": 7890123,
    "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET",
    "client_id": "Iv1.0000000000000000",
    "client_secret_env": "MITOSHI_CLIENT_SECRET"
  },
  "session_key_env": "MITOSHI_SESSION_KEY",
  "oidc": { "audience": "mitoshi" },
  "actions_config": "/etc/mitoshi/mitoshi.yaml"
}
```

O arquivo é JSON ou YAML (a mesma parte da linguagem que o `mitoshi.yaml` aceita, com leitura estrita: uma chave desconhecida ou um tipo errado aparece como `server.yaml:LINE: message`). Os segredos nunca ficam no arquivo. Ele diz o nome da variável de ambiente (`*_env`) ou o caminho de um arquivo (`private_key_file`, `webhook_secret_file`, `client_secret_file`, `session_key_file`; escolha um dos dois para cada segredo). `github.installation_id` pode ficar de fora quando há um `org`: o servidor encontra a instalação naquela organização ao iniciar. Os nomes das variáveis são livres; `session_key_env` tem de guardar pelo menos 32 bytes aleatórios. Um exemplo completo é `deploy/config/server.example.json`.

| Chave | Significado |
|---|---|
| `listen`, `public_url` | O endereço em que o servidor escuta e o endereço HTTPS de fora (para a volta do login) |
| `tls_cert`, `tls_key` | Serve TLS direto; deixe vazio atrás de um proxy TLS |
| `trusted_proxies` | As faixas CIDR cujos cabeçalhos `X-Forwarded-*` são aceitos |
| `store` | `memory`, `file:<dir>` ou um endereço `postgres://` |
| `org` | Modo simples: uma organização ou uma lista; o mesmo que `repos: ["<org>/*"]` mais `discover.orgs` |
| `repos` | Os repositórios (ou donos) de que o servidor aceita eventos |
| `access` | `default_role` (no início `viewer`; também `maintainer`, `none`) e `admins` (logins do GitHub), quando não há um arquivo de política nem um vínculo |
| `setup` | `secrets_dir`: onde a primeira configuração guarda os segredos que o GitHub devolve |
| `discover` | A descoberta de repositórios por pessoa, ligada a não ser que `enabled` seja `false` (`discover.orgs` fixa as organizações); veja [descoberta de repositórios](#repository-discovery) |
| `retention_days` | `samples` (no início 30) e `analyses` (no início 365) |
| `github` | O endereço da API, o id e a chave do App, o id da instalação, o segredo do webhook, o cliente OAuth |
| `oidc` | O emissor e a audiência que os tokens dos samplers têm de trazer. O emissor vem de `github.api_url`; a entrada `audience` da action tem de ser igual (no início `mitoshi`) |
| `identity`, `policy_file` | O provedor de login e as regras de acesso: [login e acesso](07-auth-and-access.md) |
| `actions_config` | O caminho de um `mitoshi.yaml` com [detectores, regras e destinos (`sinks`)](08-configuration.md) |

## Onde os dados ficam

| Armazenamento | Uso | Observações |
|---|---|---|
| `memory` | testes | Some quando o servidor para |
| `file:<dir>` | uma máquina | JSONL em que só se acrescenta, arquivos com `0600`; um processo por pasta |
| `postgres://...` | times | Postgres 14 ou mais novo. As migrações só andam para a frente e rodam no início, com uma trava. Segurança por linha para cada dono. Acrescente `mitoshi_role=mitoshi_app` ao endereço, não dê uma senha a ele e defina `PGPASSWORD` |

## Os webhooks e o GitHub App

`deploy/github-app/manifest.json` é o manifesto do App, o arquivo que diz ao GitHub o que ele pede. Ele pede [seis direitos](#the-rights-of-the-app), todos só de leitura, e os eventos dele são `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` e `membership`. Um App registrado antes mantém a lista antiga: acrescente o que falta no GitHub, nas configurações do App, em **Permissions & events**.

1. Copie o manifesto e troque o endereço de exemplo pelo seu `public_url`.
2. Crie o App a partir dele e gere uma chave privada.
3. Ponha `<public_url>/api/webhook` como endereço do webhook, com um segredo aleatório e longo.
4. Instale o App na organização e anote o id da instalação.

Cada entrega é conferida por HMAC.

### Os direitos do App

Para que serve cada direito, e o que para de funcionar sem ele, também quando você o tira do App mais tarde no GitHub. Se as suas regras pedem menos, deixe um direito de fora junto com os eventos dele: o GitHub só envia um evento a um App que tem o direito para isso.

O App que o [`mitoshi app create`](../DEPLOY.md#own-github-app-for-a-local-serve) cria para uma máquina pede os mesmos direitos sem **Members** e não recebe eventos.

| Direito | Para que serve | Os eventos dele | Sem ele |
|---|---|---|---|
| **Actions** | As execuções com os jobs, as etapas, os logs, os artefatos e os caches | `workflow_run`, `workflow_job` | Não há nada para mostrar: todas as páginas são feitas das execuções |
| **Checks** | Os checks de um pull request, as anotações de um job, as medições que um job guarda em um check e os sinais de uma execução que nunca começou | `check_run` | Os pull requests não mostram checks, e o motivo de uma falha vem só do log |
| **Contents** | Um arquivo: o do workflow de uma execução, como estava no commit dela. O GitHub dá o direito para o repositório inteiro; o Mitoshi não pede nenhum outro arquivo | `push` | A pipeline não tem linhas entre os jobs, o limite de tempo de um job não é conhecido, **Workflow file** fica vazio, e **What to change** (o que mudar) deduz a ordem dos jobs pelos horários. Um push chega a um pull request aberto na próxima consulta ao GitHub |
| **Members** (organização) | Os papéis que você dá a um time do GitHub, para quem entra por este App | `member`, `membership` | Ninguém recebe um papel por time. Quem perdeu o acesso ainda o tem por até 60 segundos; com os eventos ele acaba na hora |
| **Metadata** | Os nomes, a visibilidade e os tópicos dos repositórios, e se uma pessoa pode lê-los | `repository` | Não dá para deixar de fora: o GitHub o dá a todo App |
| **Pull requests** | Os pull requests com os arquivos e as revisões | `pull_request`, `pull_request_review` | Não há pull requests, nenhuma execução é comparada com a branch em que ela entra, e **Delivery** (entregas) não tem o tempo até entregar |

O App não pede os direitos abaixo. Acrescente um no GitHub quando quiser o que ele traz.

- **Deployments**, leitura: **Delivery** conta os deploys em um environment do GitHub. Sem ele, indique ali um workflow ou uma branch.
- **Administration**, leitura: quais checks uma branch exige, e os runners próprios de um repositório.
- **Self-hosted runners** da organização, leitura: quantos deles estão ocupados.
- Os direitos de escrita de que as [ações do painel](../DEPLOY.md#opt-in-write-actions-from-the-portal) precisam. Elas começam desligadas, e o `deploy/github-app/manifest.json` nunca os tem.

## Deploy

| Onde | Como |
|---|---|
| Docker Compose | Em `deploy/compose`, copie `.env.example` para `.env` e preencha, depois preencha `server.json` e `github-app.pem`, depois `docker compose up -d`. Ele escuta em `127.0.0.1`; ponha um proxy TLS na frente |
| Helm | `helm install mitoshi deploy/helm/mitoshi -f my-values.yaml`. Os segredos são citados só pelo nome (`secrets.envSecretName`, `secrets.privateKeySecretName`) |
| systemd | O programa em `/usr/local/bin/mitoshi`, a configuração em `/etc/mitoshi/`, a unidade `deploy/systemd/mitoshi.service` |

Confira:

```sh
curl -fsS https://actions.example.org/healthz
```

`GET /metrics` entrega o texto do Prometheus. Para o GitHub Enterprise Server, ponha `github.api_url` como `https://<ghes-host>/api/v3`; veja [GitHub Enterprise Server](../DEPLOY.md#github-enterprise-server) e [sem acesso à internet](../DEPLOY.md#without-internet-access).

## Samplers que enviam ao servidor

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://actions.example.org
```

## Backups e atualizações

O Postgres guarda o estado: rode `mitoshi backup` em um horário fixo (uma cópia do banco, a pasta dos arquivos grandes e um manifesto) e `mitoshi restore` em um banco vazio, que aplica as migrações e confere a corrente do registro de auditoria. Para atualizar, faça um backup, publique a imagem ou o programa novo (as migrações rodam no início) e confira `/healthz`. O passo a passo, com RPO, RTO e um treino por trimestre, está em [DEPLOY.md](../DEPLOY.md#backup-and-restore).

## Descoberta de repositórios

Cada pessoa conectada vê exatamente os repositórios que a própria identidade dela no GitHub consegue ler, dentro da lista `repos`. Com um token do GitHub na sessão (login pelo GitHub, ou uma sessão OIDC ligada ao GitHub), o servidor lista `GET /user/repos` com o token dessa pessoa, guarda a resposta por 5 minutos para ela e começa a seguir os repositórios permitidos que ainda não seguia. Um repositório que a pessoa não consegue ler no GitHub nunca é listado e responde `404`, mesmo quando o servidor o segue por causa de outra pessoa. Os papéis e as regras de acesso valem por cima disso.

```json
"discover": {"enabled": true, "orgs": ["acme"], "max_repos": 100, "api_budget": 3000}
```

| Chave | Efeito |
|---|---|
| `enabled` | `false` desliga a descoberta; o servidor só segue o que está em `repos` |
| `orgs` | Limita a descoberta a esses donos; vazio quer dizer todo dono que `repos` permite. Quando está preenchido, vale mais que a escolha salva em Settings, Organizations, que então só a mostra |
| `max_repos` | O máximo de repositórios descobertos por pessoa, primeiro os que receberam push há menos tempo (no início 100, no máximo 200) |
| `api_budget` | As consultas REST por hora que os repositórios seguidos podem gastar; as consultas ficam mais espaçadas para não passar disso (no início 3000, `0` tira o limite) |

As organizações: um administrador também pode escolher os donos em Settings, Organizations. A escolha é a chave global `org_scope`; ela fica no banco das configurações com `platform.settings: database` (as réplicas pegam uma mudança em até 30 segundos) e, sem isso, só na memória, então sem o banco ela se perde no reinício. A ordem: `discover.orgs`, depois a escolha salva, depois todos os donos. Uma escolha mais estreita vale na hora: a descoberta filtra a resposta guardada sem outra chamada ao GitHub, e os repositórios que saem deixam de ser consultados. A mudança entra na auditoria como `settings.update`.

O servidor inteiro também fica dentro de uma parte do limite por hora do token do GitHub: `github.budget_percent` (no início 20) é quanto do limite as consultas dele em segundo plano podem gastar (só contam as dele), elas ficam mais lentas quando essa parte está acabando e param até o limite voltar, o que uma pessoa pede sempre é enviado, a não ser que o próprio limite do GitHub tenha acabado, e `/api/sync` e o painel dizem isso (veja [CONFIG.md](../CONFIG.md#github-budget)).

Um repositório descoberto também precisa combinar com `repos`: a descoberta nunca alarga a lista do que é permitido. Quando a sessão não tem um token do GitHub (uma sessão OIDC que não está ligada), `GET /api/config` traz `"discovery": "rbac-only"`, e a pessoa vê os repositórios seguidos, filtrados pelos papéis e pelas regras. `"discovery": "github"` quer dizer que a lista vem do GitHub; `"off"`, que a descoberta está desligada. Os repositórios seguidos continuam seguidos até o reinício.
