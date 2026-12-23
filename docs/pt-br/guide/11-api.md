# API HTTP

<!-- description: A API JSON que o painel usa, para os seus scripts: os endereços, o quanto uma resposta é recente, os erros e como autorizar uma chamada. -->

O painel usa a mesma API JSON que você pode chamar. A referência com todas as formas é o [CONTRACT.md](../../CONTRACT.md#http-api); esta página é como usá-la.

## Experimente

Inicie o servidor em um terminal:

```sh
mitoshi serve --repo owner/name
```

Pergunte em outro:

```sh
api=http://127.0.0.1:7788/api
curl -s "$api/runs?repo=owner/name&limit=5"
curl -s "$api/run/diagnosis?repo=owner/name&id=123"
```

Logo depois do início a lista pode vir vazia por um ou dois segundos, porque o servidor está lendo o repositório: pergunte de novo. `id` é o de uma execução da primeira resposta. `attempt` escolhe uma tentativa da execução; sem ele você recebe a mais nova. Uma resposta é JSON simples, nunca embrulhado.

## Uma chamada para cada pergunta

| Você quer saber | Pergunte |
|---|---|
| Quais execuções existem, as mais novas primeiro | `GET /api/runs?repo=owner/name&limit=50` |
| O mesmo em todos os repositórios que você pode ler, em uma resposta só | `GET /api/fleet/runs?limit=50` |
| Os jobs e as etapas de uma execução, e quanto cada um levou | `GET /api/run?repo=owner/name&id=123` |
| Por que uma execução falhou | `GET /api/run/diagnosis?repo=owner/name&id=123` |
| O mesmo como um pedido para um agente | `GET /api/run/analysis?repo=owner/name&id=123&format=prompt` |
| O log de um job, como texto. Os ids dos jobs estão na resposta de `/api/run` | `GET /api/run/logs?repo=owner/name&id=123&job=456` |
| Onde uma palavra aparece nos logs lidos até agora | `GET /api/logs?query=panic%20repo:owner/name` |
| Quais testes falham, são lentos ou são instáveis | `GET /api/tests?repo=owner/name&since=7d` |
| Quanto os jobs esperam por uma máquina | `GET /api/queue?repo=owner/name&since=7d` |
| Quanto as execuções custam | `GET /api/cost?repo=owner/name&since=7d` |
| O que mudar, com o que isso economiza | `GET /api/tuning?repo=owner/name&since=7d` |
| Quais pull requests estão vermelhos | `GET /api/prs?repo=owner/name` |
| Cada mudança na hora em que acontece | `GET /api/stream?repo=owner/name`, com `curl -N` |

`since` e `until` aceitam uma hora (`2026-12-01T00:00:00Z`) ou quanto voltar no tempo (`24h`, `7d`). Uma lista longa vem em páginas: enquanto a resposta traz `next`, há mais, e a mesma chamada com `cursor=` e esse valor busca o resto. `/api/runs` devolve no máximo 200: `until=` com a hora da última busca as mais antigas. `coverage` em uma resposta diz de quantas execuções ou logs ela foi feita. Um servidor do time quer um token em cada chamada: `curl -H "Authorization: Bearer $TOKEN" ...` ([como autorizar uma chamada](#authentication)).

## Endereços

| Endereço | Devolve |
|---|---|
| `GET /api/config` | O modo, os repositórios seguidos, a pessoa conectada, as partes ligadas, os blocos do quadro, os destinos (`sinks`) e as exportações |
| `GET /api/setup` | De onde veio o token do GitHub, os escopos e o limite dele (nunca o token) |
| `POST /api/refresh` | Servidor local: busca uma vez os repositórios indicados no GitHub (`?repo=o/a,o/b`), sem pedidos repetidos e no máximo uma vez por repositório a cada 5 segundos; com um repositório, `id` e `attempt` pedem só aquela execução, `pull` pede só aquele pull request, e `look` lista de novo só os repositórios cuja hora chegou; `next_s` diz depois de quantos segundos vale perguntar de novo |
| `POST /api/runs/read` | Servidor local: lê algumas execuções concluídas de um intervalo que ninguém abriu ainda, no máximo 10 por vez, as mais novas primeiro; `failed=true` fica só com as que falharam. Responde quantas começou e quantas faltam |
| `GET /api/findings` | Os achados agrupados por detector, repositório, workflow e alvo, com a economia por semana, a tendência e `new`; `coverage` diz quantas execuções foram analisadas |
| `GET /api/failures` | Por que as execuções de um intervalo falharam: as causas, agrupadas entre repositórios, e quais execuções, jobs e etapas cada uma atingiu; nunca chama o GitHub, e `coverage` diz quantas execuções que falharam foram lidas |
| `GET /api/sync` | O quanto as execuções guardadas de cada repositório são recentes (`synced_at`, `syncing`, `stored`) e por que a última leitura de um deles falhou (`problem`); nunca chama o GitHub |
| `GET /api/runs` | O resumo das execuções de um repositório, as mais novas primeiro; `ref=default\|pr\|other` fica com um tipo de referência |
| `GET /api/cost` | Os minutos cobrados e o custo das execuções recentes de um intervalo, por repositório, workflow e classe de runner, com a tendência por dia, o que mais custa e `format=csv` |
| `GET /api/cost/window`, `/api/cost/month` | Quanto cada execução concluída de um intervalo custou por dia, com uma estimativa para as que não tiveram os jobs lidos, o que se perdeu e o custo de um pull request que entrou; o mês do calendário com a previsão e o orçamento |
| `GET /api/trends/fleet` | A duração, o sucesso e os resultados de cada repositório e workflow ao longo do tempo contra o período anterior, e as execuções em que um workflow ficou mais lento ou mais rápido |
| `GET /api/delivery` | A frequência de deploys, o tempo até entregar, a taxa de falha das mudanças e o tempo para recuperar, com a definição de deploy que cada um usou e as listas de onde foram contados |
| `GET /api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners`, `/api/tuning/storage` | Para onde foi o tempo de máquina e o que mudar; o modelo de um workflow e o que uma mudança faria com ele; o runner de que cada job precisa; caches e artefatos. Veja [O que mudar](28-tuning.md) |
| `GET /api/stats` | Os jobs (tempo de costume em `p50`, 5% mais lentas em `p95`, falhas) e os runners (tempo, minutos cobrados, custo) das execuções recentes de um intervalo |
| `GET /api/queue` | O tempo de espera (o de costume em `p50`, 5% mais lentas em `p95`, o maior) e o tempo rodando por rótulo de runner e por repositório, e quantos jobs rodam e esperam ao mesmo tempo por rótulo no intervalo, com os runners próprios no ar e ocupados quando o token consegue listá-los |
| `GET /api/queue/plan` | A espera por dia da semana e hora, e a espera que cada rótulo de runner teria com outro número de runners |
| `GET /api/tests` | Os testes mais lentos, os que mais falham e os mais instáveis das execuções recentes, lidos de artefatos JUnit e dos [registros do vtc](26-vtc.md), com os totais do cache do vtc |
| `GET /api/tests/timings` | O arquivo de tempos que o [vtc](26-vtc.md) lê, feito dos registros do vtc de um repositório e de uma branch |
| `GET /api/flaky` | Os testes que falharam e passaram no mesmo commit, os mais instáveis primeiro, com a taxa de virada e quando foram vistos pela última vez; os que estão em quarentena vêm à parte |
| `GET /api/flaky/history` | Cada execução em que um teste apareceu, as mais novas primeiro, com os commits em que ele virou |
| `GET /api/flaky/quarantine` | Os testes em quarentena: quem pôs, por quê e até quando, também os que já terminaram |
| `PUT` / `DELETE /api/flaky/quarantine` | Só administradores: põe um teste em quarentena, muda o motivo ou o fim, ou o tira de lá; entra na auditoria |
| `POST /api/admin/erasure/user`, `/repo`, `/org` | Só administradores: conta (`dry_run`) ou roda o apagamento de uma pessoa, um repositório ou uma organização; o de verdade precisa de `confirm` com o nome e entra na auditoria só com os números |
| `GET /api/run` | A visão de uma execução: jobs, etapas, shards, análise |
| `GET /api/run/samples` | As medições do runner de um job |
| `GET /api/run/analysis` | A análise em JSON, ou `format=md` ou `format=prompt` |
| `GET /api/run/logs` | O log de um job concluído, como texto |
| `GET /api/logs`, `GET /api/logs/around` | A busca nos logs de jobs que o servidor tem, e as linhas antes e depois de uma delas |
| `GET /api/run/cache` | O que cada etapa fez com um cache: um acerto, um acerto em parte, uma falta ou uma gravação, com a chave, o tamanho e o tempo |
| `GET /api/run/diagnosis` | Falhas, anotações e problemas de entrega |
| `GET /api/run/graph` | Os jobs e as ligações de `needs:` de uma execução |
| `GET /api/trends` | Um ponto de duração por execução, a mais antiga primeiro |
| `GET /api/overview` | Os cartões dos repositórios e um resumo; cada cartão diz a saúde com a regra por trás dela e o que as execuções fizeram, trecho por trecho; `org=` fica com uma organização |
| `GET /api/me/preferences`, `PUT /api/me/preferences` | A área de trabalho da pessoa conectada: organização, favoritos e quadros |
| `GET /api/dashboards`, `GET /api/dashboards/{id}` | Servidor do time: os quadros que todos veem, e um deles com os blocos |
| `PUT` / `DELETE /api/dashboards/{id}` | Divide com todos, muda ou remove um; precisa de `share_dashboards` e da versão de que a mudança partiu, para que ninguém escreva por cima da mudança de outra pessoa; auditado |
| `GET /api/follows`, `POST /api/follows`, `DELETE /api/follows` | As execuções que a pessoa conectada [segue](03-the-portal.md#follow-a-run): até onde cada uma foi e como terminou, e os destinos que podem ser avisados; `POST` recebe `{"repo","id","sinks"}` |
| `GET /api/prs`, `GET /api/pr` | Os pull requests com o resumo dos checks |
| `GET /api/pr/runs` | As execuções dos workflows na branch de um pull request, commit por commit |
| `GET /api/pr/files`, `GET /api/pr/context` | Os arquivos mudados com os patches; as issues que ele fecha e o estado da revisão |
| `GET /api/run/e2e/compare`, `/api/pr/e2e` | O que uma execução, ou as de um pull request, fizeram com os testes: falhas novas, conhecidas e corrigidas, testes instáveis, testes que entraram ou sumiram |
| `GET /api/run/interface`, `/api/run/interface/view` | Quais controles da [interface](30-interface-and-accessibility.md) os testes de uma execução usaram, as telas que nenhum teste abriu e o que a execução mudou; uma tela com o lugar dos controles dela. O primeiro aceita `format=csv` |
| `GET /api/run/a11y` | Os problemas de acessibilidade das páginas que os testes de uma execução conferiram: novos, conhecidos e corrigidos. Aceita `format=csv` |
| `GET /api/pr/interface` | O que as execuções de um pull request mudaram: controles novos sem um teste, problemas novos de acessibilidade |
| `GET /api/interface` | A parte dos controles em uso ao longo do tempo, as telas que os testes menos usam e as regras que voltam, cada linha com a execução de onde foi lida; `format=csv` com `list=runs`, `views` ou `rules` |
| `GET /api/run/workflow` | O arquivo do workflow de uma execução, no commit dela |
| `GET /api/run/artifacts` | Os artefatos que uma execução enviou (só os dados deles; o download continua no GitHub) |
| `GET /api/run/e2e` | Os [testes](27-end-to-end-tests.md) de uma execução, de qualquer ferramenta: totais, shards, arquivos, os primeiros 5.000 testes e os grupos de falhas; `format=csv` traz todos os testes |
| `GET /api/run/e2e/tests` | Os testes de uma execução que um filtro deixa passar, uma página por vez |
| `GET /api/run/e2e/causes` | Por que os testes de uma execução falharam, cada causa com o texto de uma falha. Precisa de `export` |
| `GET /api/run/e2e/test`, `/api/run/e2e/media` | Um teste com as tentativas, os erros, as etapas e as mídias; os bytes de uma mídia. Precisam de `export` |
| `GET /api/run/e2e/replay` | As [etapas](27-end-to-end-tests.md#replay-a-test) de uma tentativa gravada, com os erros, as páginas, o console e as requisições ([REPLAY.md](../REPLAY.md)). Precisa de `export` |
| `GET /api/run/e2e/timeline` | Uma linha por máquina e por processo dela, e quanto tempo a execução levaria em outro número de máquinas |
| `GET /api/e2e` | As execuções guardadas com testes, a taxa de sucesso e a de instabilidade, a tendência por dia ou hora com o tamanho da suíte. Esta e as quatro linhas seguintes aceitam `format=csv` e os [mesmos filtros](../../CONTRACT.md#filters-of-the-test-lists): workflow, branch, ferramenta, projeto, marca, sistema e autor |
| `GET /api/e2e/suites` | Cada ferramenta de cada repositório: quantas execuções falharam ou foram instáveis, o tempo e o tamanho |
| `GET /api/e2e/specs`, `/api/e2e/tests` | Os arquivos de teste e os testes, primeiro os mais lentos, os que mais falham ou os mais instáveis; uma lista de testes em uma dessas ordens só traz os que têm um tempo, falharam ou são instáveis |
| `GET /api/e2e/errors`, `/api/e2e/errors/tests` | Os erros mais comuns com os números, a primeira e a última vez e a execução mais nova; os testes que tiveram um deles. O texto precisa de `export` |
| `GET /api/e2e/history` | Os resultados anteriores de um teste, os mais novos primeiro, e o mesmo teste em cada projeto |
| `GET /api/run/annotations` | As anotações que os jobs de uma execução deixaram nos checks |
| `GET /api/stream` | Eventos enviados pelo servidor (SSE): as listas e as visões das execuções à medida que mudam, um evento `answer` quando o GitHub foi consultado por trás de uma resposta que você recebeu e ela mudou, e um evento `follows` quando uma execução que você segue mudou; `answers=true` traz só esses dois |
| `GET`, `POST /api/tokens`, `DELETE /api/tokens/{id}` | Os seus próprios tokens de API: listar, criar (o segredo aparece uma vez), revogar ([AUTH.md](../AUTH.md#api-tokens)) |
| `GET /api/admin/tokens`, `DELETE /api/admin/tokens/{id}` | Só administradores: todos os tokens, e revogar qualquer um |
| `GET`, `PUT`, `DELETE /api/admin/service-accounts[/{name}]`, `POST .../{name}/tokens` | Só administradores: as contas de serviço e os tokens delas |
| `POST /api/ingest` | O envio do sampler (NDJSON) |
| `POST /api/webhook` | O webhook do GitHub, só no servidor do time |
| `GET /badge/{owner}/{repo}.svg` | O [selo](27-end-to-end-tests.md#a-badge-for-a-readme) dos testes de navegador: público, para os repositórios que a configuração lista |
| `GET /card/run/{owner}/{repo}/{id}/{attempt}.png`, `/card/pr/{owner}/{repo}/{number}.png`, `/card/repo/{owner}/{repo}.png`, `/card/mitoshi.png` | A imagem do [cartão de um link](03-the-portal.md#the-card-of-a-link): do que qualquer um que alcança o servidor pode ler, e a geral para todo o resto |
| `GET /healthz`, `GET /readyz`, `GET /metrics` | Se está vivo, se está pronto (consulta ao banco) e o texto do Prometheus |

## O quanto uma resposta é recente

Um `GET` é respondido na hora com o que o servidor tem, também depois de um reinício, e o GitHub é consultado por trás da resposta. Só se espera pelo que nunca foi lido, no máximo 1,5 segundo pela lista das execuções de um repositório, e o mesmo tempo por uma execução que ainda andava na última leitura: `GET /api/run` nunca diz que uma execução continua quando o servidor sabe o fim dela. Uma resposta sobre uma execução ou um pull request diz em `at` quando o GitHub a confirmou pela última vez, e em `reading` quantas consultas estão em andamento. Um script que precisa do que o GitHub diz agora envia o cabeçalho `Mitoshi-Read: fresh`: a resposta então vem depois de o GitHub ser consultado. Com `Mitoshi-Read: ahead` o GitHub nunca é consultado: a resposta é o que o servidor tem, ou um `204` vazio com o cabeçalho `Mitoshi-Held: no` quando falta uma parte.

```sh
curl -s -H 'Mitoshi-Read: fresh' "http://127.0.0.1:7788/api/pr?repo=owner/name&number=42"
```

Quando as execuções de um repositório ainda não são conhecidas depois desse tempo, a resposta vem sem elas e diz isso em dois cabeçalhos: `Mitoshi-Unread: pending`, e `Retry-After` com os segundos depois dos quais perguntar de novo. `paused` diz que o limite do GitHub segura a leitura, e `refused` que o GitHub não deu as execuções; sem `Retry-After`, outra tentativa terminaria igual. Uma lista vazia sem `Mitoshi-Unread` quer dizer que o repositório não tem execuções.

## Erros

Todo erro é `application/problem+json` (RFC 9457), e toda resposta traz `X-Request-Id`:

```json
{"type":"https://mitoshi.versatile.sh/problems/not_found","title":"Not Found","status":404,"detail":"not found","code":"not_found","instance":"/api/run","request_id":"..."}
```

`code` é um destes: `not_found`, `forbidden`, `unauthenticated`, `rate_limited`, `upstream_unavailable`, `timed_out`, `bad_request`, `too_many_values`, `not_linked`, `conflict`, `internal`. `rate_limited` é 429 e acrescenta `retry_after_s`. `timed_out` é 504: a resposta não ficou pronta em 28 segundos. Depois de um `GET`, `retry_after_s` diz quando pedir de novo, e esse pedido continua do que já foi lido. Depois de uma mudança não há `retry_after_s`: uma parte dela pode ter acontecido, então olhe antes de repetir. O log de um job pedido antes de ele terminar é `409 not_ready` (no endereço dos logs), descrito em [DIAGNOSIS.md](../DIAGNOSIS.md). Os arquivos de um teste de navegador acrescentam `expired`, `disabled`, `too_large`, `unsupported`, `damaged` e `503 not_ready`, que diz quando perguntar de novo ([CONTRACT.md](../../CONTRACT.md)).

Uma leitura recusa um parâmetro que ela não aceita, para que um nome digitado errado nunca passe por uma resposta. O `detail` diz qual nome você quis dizer, ou quais existem:

```text
unknown parameter "limt", did you mean "limit"?
limit must be a whole number from 1 to 200, not "100000"
```

## Como autorizar uma chamada

| Modo | Como uma chamada é autorizada |
|---|---|
| `serve`, `watch` | Sem login, só na própria máquina. Com `--allow-remote`, abra uma vez o endereço de uso único para receber um cookie |
| `server` | O cookie de sessão de `/auth/login`. Sem uma sessão válida a resposta é `401`. Com um provedor de identidade, até a conta do GitHub ser ligada a resposta é `403`. Cada endereço precisa de uma ação das regras de acesso ([login e acesso](07-auth-and-access.md)) |
| Envio do sampler | `Authorization: Bearer <OIDC token>` no servidor do time; um token por processo na máquina local; um token de API `ingest` nos dois |
| Scripts e automação | `Authorization: Bearer mts_...`, um token de API com os escopos `read`, `ingest`, `metrics` ou `admin`, limites de repositório se você quiser e uma validade obrigatória. Ele pode fazer o que os escopos dele e o papel do dono permitem ao mesmo tempo ([AUTH.md](../AUTH.md#api-tokens)) |

O token do GitHub nunca sai do servidor, e nenhum endereço o devolve.
