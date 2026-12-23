# Logs e diagnóstico

<!-- description: Como o log de um job que falhou vira uma lista de falhas com causa e dica: leitores, ordem, testes instáveis e entregas. -->

Como um job que falhou vira uma lista de falhas, cada uma com uma dica. A parte pura está em `internal/diag`; o acesso ao GitHub, em `internal/github` (`DiagSource`); os endereços HTTP, em `internal/server/api/api_diag.go`; os achados, em `internal/detect/fail.go`.

## Endereços

| Endereço | Precisa de | Devolve |
| --- | --- | --- |
| `GET /api/run/logs?repo=&id=&attempt=&job=[&step=]` | `read_runs` e `export` | `text/plain`, sem os códigos ANSI, com os segredos já mascarados pelo GitHub, no máximo 5 MB, aceita `Range` |
| `GET /api/run/diagnosis?repo=&id=&attempt=` | `read_runs` | `{failures, annotations, delivery}` |

Os erros são `application/problem+json` com `code`: `bad_request`, `not_found`, `not_ready` (409, o job ainda roda), `rate_limited` (429 com `retry_after_s`), `upstream_unavailable`. O servidor nunca escreve linhas de um log no log dele; ele escreve o repositório, o id do job e o texto do erro da chamada.

## Logs

O GitHub só entrega `GET /repos/{o}/{r}/actions/jobs/{id}/logs` depois que o job termina, por um redirecionamento. O cliente o segue e nunca manda o token para o endereço de destino. O log de um job concluído fica em cache pelo repositório e pelo id do job (64 MB no total). Quando uma página precisa dos logs de muitos jobs de uma execução terminada, eles vêm do arquivo da execução em uma requisição só ([o cliente do GitHub](../CONTRACT.md#github-client)). De um log com mais de 5 MB fica o fim, porque é lá que estão as falhas; `skipped_lines` é o número de linhas deixadas de fora no começo, e todo `log_line` já as inclui.

O log de um job é cortado em etapas pelas marcas dele: as primeiras linhas são a etapa 1 (`Set up job`), e cada linha `##[group]Run ` fora de outro grupo, `Post job cleanup.` e `Cleaning up orphan processes` começam a etapa seguinte que escreveu algo. Etapas puladas ou que nunca começaram não têm log e ficam fora da conta. Se um grupo do usuário se chama `Run ...`, o corte pode se deslocar em uma etapa; marcas além do número de etapas são ignoradas.

## Falhas

Todos os leitores passam por cada etapa que falhou, e as falhas deles são juntadas. Se nenhum reconhece nada, a última linha `##[error]` vira uma falha `unknown` daquela etapa. Uma etapa cancelada não é uma falha por si só; um job cancelado sem causa vira uma falha `cancelled`.

| Leitor | Ferramenta | Tipo | O que reconhece |
| --- | --- | --- | --- |
| `gotest.go` | `go test` | test, timeout | `--- FAIL: TestX` com subtestes (os pais ficam de fora), um panic junto do teste dele, `test timed out`, `WARNING: DATA RACE`, `FAIL pkg`, eventos de `-json` |
| `gobuild.go` | `go build`, `go vet`, `go` | build, dependency | `file.go:line:col: msg`, `[build failed]`, uma linha que falta no `go.sum` |
| `jest.go` | `jest`, `vitest` | test, build | `FAIL path`, `● Suite › test`, `Test suite failed to run`, `FAIL path > test` |
| `playwright.go` | `playwright` | test | o bloco numerado de cada teste que falhou, como os relatores `list`, `line`, `dot` e `github` o escrevem: o teste, o lugar dele, o que era esperado e o que veio. Um teste que passou em uma nova tentativa não é uma falha |
| `cypress.go` | `cypress`, `mocha` | test, build | a lista numerada abaixo de `N failing` de cada arquivo de testes: o teste ou o hook, a linha do arquivo, o que era esperado e o que veio. Um arquivo que o Cypress não conseguiu carregar é uma falha do tipo build |
| `pytest.go` | `pytest` | test, dependency, build | o resumo curto (`FAILED path::test - msg`, `ERROR`) e a parte que corresponde a ele |
| `junit.go` | `junit` | test | artefatos JUnit XML passados em `Input.JUnit` |
| `lint.go` | `golangci-lint`, `eslint`, `oxlint` | lint | `file:line:col: msg (linter)`, os formatos stylish e unix do ESLint, o gráfico do oxlint |
| `tsc.go` | `tsc` | build | `file(line,col): error TSxxxx` e a forma com cores |
| `npm.go` | `npm`, `pnpm`, `yarn` | dependency | `ERESOLVE`, `ETIMEDOUT`, `E404`, `ERR_PNPM_*`; `ELIFECYCLE` só quando não há nada melhor |
| `docker.go` | `docker` | build | `failed to solve`, a instrução que falhou e a linha do Dockerfile |
| `rules.go` | `runner`, `github`, `git`, `registry`, `network`, `actions` | infra, dependency, permission, timeout | o runner que foi desligado, a comunicação perdida, o disco cheio, a saída 137 ou a falta de memória, os limites de requisições, `Resource not accessible by integration`, credenciais inválidas, 403, publickey, acesso negado pelo registro de pacotes |

Quando nenhum leitor reconhece nada, o código de saída da última linha `##[error]` classifica a etapa: 127 é `dependency`, "Command not found: <cmd>" (o comando vem de linhas como `<name>: command not found`, `: not found`, `exec: "<name>": executable file not found` ou `No such file or directory`), 126 é `permission`, "Command not executable", 143 é `cancelled`, "Process terminated (SIGTERM)", 124 é `timeout`, "Command timed out"; 137 fica com a regra da falta de memória.

Uma etapa em que nenhum leitor reconhece nada recebe uma falha genérica. A mensagem e o trecho dela vêm do fim da etapa: a última linha `##[error]` marca o trecho e, quando essa linha é só `Process completed with exit code N`, a primeira linha de falha antes dela (em até 29 linhas) vira a mensagem. Linhas de falha são `✘`, `✖`, `×`, `FAIL`, `Error:`, `Assertion failed`, `AssertionError` no começo de uma linha, ou qualquer linha `##[error]`. Sem uma linha `##[error]`, é a última linha de falha que marca o trecho. O cabeçalho `##[group]` nunca é escolhido como trecho, a não ser que a etapa não tenha escrito mais nada.

`Split` dá a cada etapa as linhas dela. Um log do GitHub não diz o nome das etapas, então uma etapa começa na linha em que o runner mostra o que ele roda: `##[group]Run <command>`, `Post job cleanup.` para o fim de uma action, `##[group]Checking docker version` para `Initialize containers`, `Print service container logs:` ou `Stop and remove container:` para `Stop containers`, e `Evaluate and set job outputs` ou `Cleaning up orphan processes` para `Complete job`. Quem decide é o relógio: uma linha dessas só começa uma etapa quando aquela etapa rodou naquele segundo, então um script que escreve `##[group]Run` não desloca as etapas depois dele. Uma etapa com o nome de uma action só começa em uma linha com essa action, que o runner corta em 35 caracteres. As linhas entre `##[start-action` e `##[end-action` são as etapas internas de uma action composta e ficam na etapa dela. Um log que perdeu o começo inicia na etapa que rodava na primeira linha dele. Uma etapa que falhou antes de o comando dela aparecer, como uma action que não pôde ser carregada, recebe as linhas a partir do primeiro `##[error]` dela. O log de uma etapa no aplicativo web (`web/src/features/joblog/stepLines.ts`) segue as mesmas regras, e os dois são testados com os casos de `internal/diag/testdata/steps.json`.

Uma etapa que falhou e não tem nenhuma linha no log é citada por uma falha sem trecho; as etapas que passaram nunca levam a culpa por ela.

`diag.Refine` passa pelas falhas da execução inteira. Ele junta em uma só, com `job_ids` e `count`, as falhas idênticas de jobs irmãos (o mesmo número de etapa, tipo, ferramenta, teste ou lugar e título). Ele transforma a falha genérica de um job que só confere os outros (um nome de etapa ou de job como "...succeeded", "gate", "ci-ok", "all checks"; só entre os jobs que falharam e estão nos `needs` dele, vistos também através dos jobs pulados no meio, quando se conhecem) no tipo `gate`, "Red only because <jobs> failed", com os ids das falhas em `upstream`. E ele explica um job cancelado quando o histórico mostra uma execução mais nova do mesmo workflow e da mesma branch, criada em até 90 segundos do cancelamento (cancel-in-progress da concorrência), ou um irmão da mesma matriz que falhou e terminou logo antes dele (fail-fast). A API não diz quem cancelou uma execução à mão, então esse caso fica com o texto genérico.

`diag.Order` põe as falhas de uma execução em ordem, a primeira é o melhor lugar para começar, e todo leitor mantém essa ordem: a aba Failures, a execução em JSON para um assistente, o prompt e o MCP. A falha de um job vem depois das falhas dos jobs de que ele depende, a falha de uma etapa posterior vem depois da etapa que quebrou primeiro, e os jobs que só conferem os outros vêm por último. Entre as demais, o que quebrou por si só vem antes das falhas instáveis e dos jobs cancelados, e uma causa conhecida vem antes de uma desconhecida. As dependências vêm do arquivo de workflow da execução (`Job.Needs`, os nomes dos jobs ou dos grupos de matriz da execução); sem elas, um job que o GitHub criou depois que um job com falha terminou vem depois dele. `upstream` cita as falhas que vieram antes: as que um job desses informa, as de uma etapa anterior do job ou as dos jobs com falha de que ele depende. Fica vazio em uma falha que se explica sozinha e em uma que só foi posta em ordem pelo tempo.

Uma falha tem `id` (estável para o mesmo job, etapa, tipo, ferramenta, teste ou lugar, e título), `kind`, `tool`, `rule` (a regra do lint que encontrou a falha, quando a linha diz qual foi), `title`, `test`, `file`, `line`, `message`, um `excerpt` de no máximo 30 linhas de no máximo 400 bytes, `log_line` (contada a partir de 1 no log inteiro do job) e uma `hint`. A saída de lint, de TypeScript e do golangci-lint para em 25 falhas por ferramenta, com uma falha de resumo para as outras.

As anotações dos jobs que falharam acrescentam falhas que não têm log, como `The runner ... lost communication with the server` e `exceeded the maximum execution time` (tipo `timeout`, na etapa que foi cortada, também em um job que o GitHub chama de cancelado); elas não se repetem quando o log já deu a mesma falha.

Tudo o que vem do CI (títulos, testes, arquivos, mensagens, trechos) é texto em que não se confia, com tamanho limitado e sem caracteres de controle. `Failure.Hint` cita o teste, o pacote ou o arquivo nos comandos dela, para quem lê; os achados nunca a copiam: `Finding.Happened` e `Finding.Action.Text` são textos fixos para cada tipo, e o texto da falha fica em `Finding.Untrusted`.

## Quarentena

`diag.MarkQuarantined` define `quarantined` em uma falha cujo `test` é um teste em quarentena do repositório, ou um subteste dele (só o nome, ou a suíte com `.`, `/`, `::` ou um espaço antes dele), quando a quarentena ainda não acabou. O motor e o `GET /api/run/diagnosis` a aplicam em cada leitura, então tirar um teste da quarentena vale na hora. FAIL001 a FAIL007 pulam as falhas em quarentena.

## Instáveis

`diag.MarkFlaky` define `flaky` quando o mesmo job (pelo nome) passou em uma tentativa posterior da mesma execução, ou passou no mesmo commit e workflow no histórico. Uma tentativa posterior que falhou só conta como passada quando as falhas diagnosticadas dela são conhecidas e não têm esta falha. O servidor lê as tentativas posteriores com `GetRun` (no máximo quatro) e o histórico com `History`. Falhas canceladas nunca são instáveis. `first_seen_run` é a execução mais antiga do workflow que já tinha essa falha. O servidor procura entre as dez execuções anteriores a esta, nas que ainda têm o diagnóstico em cache (`FlakyInput.KnownRuns`), então a falha pode ser mais antiga que a execução citada.

## Entrega

Com um GitHub App configurado, `AppTokens.Deliveries` lista `GET /app/hook/deliveries` com o JWT do App (no máximo cinco páginas, a mais nova primeiro), e as entregas que falharam de eventos que movem execuções viram problemas `webhook_failed` com o GUID da entrega. A lista fica em cache por um minuto.

Sem um App, `diag.Inferred` marca o que os tempos mostram, com `inferred: true`: uma execução ou um job na fila há mais de 10 minutos é `queued_too_long`, ou `runner_offline` quando o job pede um runner próprio; uma suíte de checks `github-actions` sem nenhuma execução depois de 10 minutos é `webhook_missing`; um limite esgotado da API é `rate_limited`.

## Achados

`detect.All()` inclui os detectores FAIL e OPS. Eles leem `model.Input.Diagnosis`, então o motor precisa preenchê-lo antes do `detect.Analyze` para que os achados apareçam.

| Detector | De onde vem |
| --- | --- |
| FAIL001 a FAIL006 | as falhas dos tipos test, lint, build, infra, dependency e permission que não são instáveis nem estão em quarentena |
| FAIL007 | as falhas com `flaky` que não estão em quarentena nem são do tipo `gate` |
| OPS001 | `webhook_failed` e `webhook_missing` |
| OPS002 | `queued_too_long` e `runner_offline` |

No máximo 25 achados por detector; a confiança é `medium` em um problema deduzido.

## Como as partes se ligam

O servidor encontra as chamadas dos logs pela fonte que ele já tem: um `github.NewDiagSource(source, client, app)` no lugar de `github.NewSource(client)` liga a função (também através da fonte local, que junta as duas). Uma fonte sem esses métodos responde `not_found` nos logs e só devolve os problemas deduzidos no diagnóstico.
