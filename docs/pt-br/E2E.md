# Kit de ponta a ponta

<!-- description: Como comprovar cada função do Mitoshi com execuções reais e leves do GitHub Actions, em que cada caso é criado de propósito. -->

Como comprovar cada função do Mitoshi com execuções reais do GitHub Actions que pesam pouco. Um workflow sintético cria cada caso de propósito; o `e2e/verify` consulta um Mitoshi em funcionamento e mostra uma tabela com PASS ou FAIL. Nada aqui começa sozinho: os workflows só têm `workflow_dispatch`, e é você quem inicia cada um.

Esta página substitui a matriz de aceite de [VALIDATION.md](VALIDATION.md) em tudo o que lá está marcado com "Dispatch". As linhas 8 (repetição dos webhooks) e 11 (teste rápido do MCP) daquela página continuam valendo; a variável com o segredo dos webhooks agora é `MITOSHI_WEBHOOK_SECRET`.

## O que há no kit

| Peça | O que é |
| --- | --- |
| `.github/workflows/e2e-synthetic.yml` | A matriz. 18 jobs: 17 em `ubuntu-latest` e um em `macos-latest`. Entradas: `slow`, `failures`, `relay` |
| `.github/workflows/e2e-cancel.yml` | Um job de 90 s com `cancel-in-progress`; iniciado duas vezes, ele dá uma execução cancelada pela concorrência |
| `.github/workflows/e2e-offline.yml` | Um job que pede um runner que ninguém tem, então ele fica na fila |
| `.github/workflows/e2e-overhead.yml` | A medição do custo do sampler: job `bare`, job `sampled`, job `report` |
| `.github/workflows/e2e-interface.yml` | Os coletores da interface, os do guia, em Playwright e em Cypress: duas máquinas para cada um, job `check`, job `cost` ([abaixo](#the-interface-collectors)) |
| `.github/workflows/e2e-replay.yml` | O gravador dos testes de navegador em Cypress, Selenium, WebdriverIO e Puppeteer: jobs `cypress`, `other`, `check` e `cost` ([abaixo](#the-recorder-of-browser-tests)) |
| `e2e/verify` | Programa em Go, só com a biblioteca padrão. Consulta a API e confere tudo o que é esperado abaixo |
| `e2e/sink-receiver` | Um endereço em loopback para os três destinos; confere as assinaturas dos webhooks e lista o que chegou |
| `e2e/config/mitoshi.e2e.yaml` | Configuração com limites, uma regra, um detector externo e três destinos (`sinks`) |
| `e2e/webhook-replay`, `e2e/oidccheck` | Programas de apoio que já existiam: entregas de webhook assinadas e a conferência do token OIDC |
| `e2e/overhead-workload`, `e2e/overhead-report` | O trabalho fixo e o relatório da medição do custo |
| `e2e/interface` | Uma página de exemplo, os mesmos testes para Playwright e para Cypress e o teste em Go que compara o que os dois coletores escreveram |
| `e2e/replay` | O projeto que o `e2e-replay` roda e o teste em Go que abre cada gravação que ele escreveu |

## A matriz

Cada job do `e2e-synthetic` existe para criar um caso que se pode ver. Os `needs` formam o grafo: `prepare` vem antes de todos os jobs, e `ci-ok` espera por todos eles.

| Job | O que faz | O que comprova | Conferência |
| --- | --- | --- | --- |
| `prepare` | `sleep 3` | a raiz do grafo da pipeline | G01 |
| `shards (1..4)` | `sleep` de 20, 25, 30 e 70 s com o sampler | a divisão desigual dos shards e a ideal, PAR001, a porcentagem de cada etapa | R02, R03, R04 |
| `burn`, etapa `CPU burn` | um `yes` por núcleo durante 25 s | CPU, saturação `cpu`, RES002, `yes` entre os processos mais pesados | S01, S05, R05 |
| `burn`, etapa `Memory alloc` | mantém a memória até 92% ocupada por 20 s | RAM, saturação `memory`, RES003 | S02, R05 |
| `burn`, etapa `Disk write` | escreve 1 GiB com `dd conv=fsync` | a escrita em disco de cada etapa | S03 |
| `burn`, etapa `Idle` | `sleep 15` | uma etapa quieta continua quieta | S04 |
| `profile` | `go test -json` de três pacotes, 6 s de CPU cada um, com `progress-file` | o perfil de cada etapa (processos e tarefas), a porcentagem ao vivo | S06, S07, L02 |
| `go-test-fail` | mascara um valor e depois roda um teste em Go que falha de verdade | uma falha de go test, FAIL001, a leitura dos logs, um log mascarado, o prompt de correção para a IA | D01, D09, X01, X02, X03 |
| `lint-fail` | mostra linhas no estilo do golangci-lint e sai com 1 | uma falha de lint, FAIL002 | D02, D09 |
| `tsc-fail` | mostra um erro do `tsc` e sai com 2 | um erro de TypeScript, FAIL003 | D03, D09 |
| `missing-tool` | roda um comando que não existe | a saída 127 "Command not found", FAIL005 | D04, D09 |
| `oom-kill` | `sh -c 'kill -9 $$'` | a saída 137 como fim por falta de memória (simulada, nenhuma memória é usada), FAIL004 | D05, D09 |
| `flaky` | falha na tentativa 1, passa na tentativa 2 | uma nova tentativa de um teste instável, FAIL007 | D08 |
| `failfast (boom, slow)` | `boom` falha depois de 6 s, `slow` é cancelado pelo `fail-fast` | cancelado pelo fail-fast da matriz | D06 |
| `oidc-self-test` | confere o token OIDC | os claims do OIDC | veja a linha 9 de VALIDATION.md |
| `darwin` | `sleep 10` com o sampler em `macos-latest` | o sampler no darwin | veja a linha 10 de VALIDATION.md |
| `ci-ok` | a etapa `All checks succeeded` falha quando algum job de que ela depende falhou | a falha de um job que só confere os outros e aponta para a causa | D07 |

A execução sempre termina em `failure`, de propósito. Inicie com `failures=false` para ter uma base verde: os jobs que falham são pulados, e o `ci-ok` passa.

Os casos simulados mostram a saída de ferramentas de verdade (o `go test` é a própria ferramenta; o lint, o `tsc` e o fim forçado são escritos ou enviados por `printf` e `kill`). Assim os leitores do diagnóstico veem o que uma falha real daria, sem instalar um linter nem o Node.

## Antes de começar

1. Os workflows do kit já na branch padrão: o GitHub só inicia um workflow que ele já conhece dali. O passo 5 inicia depois o mesmo arquivo a partir de outra ref.
2. `gh auth login` com leitura do Actions, ou `MITOSHI_TOKEN` definido. O `serve` procura o token nesta ordem: `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` e depois `gh auth token`. Ele não sai do processo.
3. `openssl` e o Go na versão do `go.mod`.
4. As portas `7788` (painel), `9099` (quem recebe os avisos) e `8080` (um servidor do time provisório, só para a linha dos webhooks) livres.

Defina o repositório uma vez:

```sh
export REPO=versatile-sh/mitoshi
```

## Passos

### 1. Inicie quem recebe os avisos e o Mitoshi, antes de qualquer execução

Os destinos só avisam sobre execuções que terminam depois que o processo começou, então inicie os dois primeiro. Os três endereços são segredos para o Mitoshi e vêm do ambiente, nunca do arquivo.

```sh
export MITOSHI_E2E_HOOK=http://127.0.0.1:9099/hook
export MITOSHI_E2E_HOOK_SECRET="$(openssl rand -hex 24)"
export MITOSHI_E2E_SLACK=http://127.0.0.1:9099/slack
export MITOSHI_E2E_GENERIC=http://127.0.0.1:9099/generic

go run ./e2e/sink-receiver &
go build -o /tmp/mitoshi ./cmd/mitoshi
/tmp/mitoshi serve --repo "$REPO" --config e2e/config/mitoshi.e2e.yaml --store file:/tmp/mitoshi-e2e-store --open=false &
```

É preciso passar o `--config` à mão: detectores externos nunca rodam a partir de um arquivo encontrado pelo nome.

### 2. A execução principal, vista ao vivo

```sh
gh workflow run e2e-synthetic -R "$REPO"
sleep 10
export RUN=$(gh run list -R "$REPO" --workflow e2e-synthetic -L 1 --json databaseId -q '.[0].databaseId')
go run ./e2e/verify -repo "$REPO" -run "$RUN" -live -config -sink http://127.0.0.1:9099
```

`-live` consulta a execução a cada 2 s enquanto ela roda, anota o que vê e depois confere a execução terminada. Leva cerca de 4 a 8 minutos. As conferências ao vivo, de `L01` a `L05`, precisam que o `verify` comece antes do fim da execução; se ela terminar primeiro, elas falham com uma mensagem que diz isso, e iniciar o workflow de novo as repete.

Enquanto a execução roda, abra `http://127.0.0.1:7788/run/$REPO/$RUN/1` em um navegador e veja: a linha na lista de execuções, as porcentagens das etapas mudando, os gráficos de CPU, RAM e disco de `burn`, o perfil de `profile`, o cartão da divisão desigual dos shards, o grafo com os níveis dele e um achado provisório que vira definitivo.

### 3. A nova tentativa do teste instável

Quando a execução principal tiver terminado:

```sh
gh run rerun "$RUN" -R "$REPO" --failed
```

Espere a nova tentativa terminar (os outros jobs com falha também falham de novo; é o esperado). Depois confira a tentativa 1, que é onde está a falha instável:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -attempt 1 -rerun -config
```

Sem `-rerun`, a conferência `D08` aparece como SKIP, nunca como PASS.

### 4. A piora

Espere até que nada do `e2e-synthetic` esteja rodando e então:

```sh
gh workflow run e2e-synthetic -R "$REPO" -f slow=true
sleep 10
export SLOW=$(gh run list -R "$REPO" --workflow e2e-synthetic -L 1 --json databaseId -q '.[0].databaseId')
```

Quando ela terminar, `R06` compara `Run shard 1` das duas execuções (de cerca de 20 s para 40 s) e espera o veredito `worse` (pior). O veredito precisa de histórico, então a execução de base tem de ter terminado antes.

### 5. O pull request com a contagem dos checks

```sh
git switch -c e2e/checks
git commit --allow-empty -m "test: e2e checks counts"
git push -u origin e2e/checks
gh pr create -R "$REPO" --draft --title "e2e: checks counts" --body "Scratch pull request for the e2e kit; close without merging."
gh workflow run e2e-synthetic -R "$REPO" --ref e2e/checks
export PR=$(gh pr list -R "$REPO" --head e2e/checks --json number -q '.[0].number')
```

O grupo dele é por ref, então ele não cancela a execução do passo 2. Quando ela terminar, `P01` espera que o resumo dos checks do pull request tenha o estado `failure`, com pelo menos um sucesso e uma falha, e que a linha da lista concorde com o detalhe. Depois feche o pull request e apague a branch.

### 6. Cancelada pela concorrência

```sh
gh workflow run e2e-cancel -R "$REPO"
sleep 20
gh workflow run e2e-cancel -R "$REPO"
sleep 15
export CANCEL=$(gh run list -R "$REPO" --workflow e2e-cancel -L 2 --json databaseId,conclusion -q '.[] | select(.conclusion=="cancelled") | .databaseId')
```

O segundo início tem de vir em até 90 s depois do primeiro. `D10` espera uma falha `cancelled` com uma mensagem que cita o grupo de concorrência.

### 7. Um runner que nunca chega

```sh
gh workflow run e2e-offline -R "$REPO"
sleep 700
export OFFLINE=$(gh run list -R "$REPO" --workflow e2e-offline -L 1 --json databaseId -q '.[0].databaseId')
```

Depois de 10 minutos, `D11` espera o problema deduzido `runner_offline` (o job pede um runner próprio) e um achado `OPS002`. Depois cancele: `gh run cancel "$OFFLINE" -R "$REPO"`. Um job na fila não custa nada.

### 8. Os webhooks e o servidor do time

Siga a "Linha 8" de [VALIDATION.md](VALIDATION.md) com estas mudanças: a variável com o segredo é `MITOSHI_WEBHOOK_SECRET`, a lista de repositórios tem `versatile-sh/mitoshi`, e a configuração do servidor pode ter também `"actions_config": "e2e/config/mitoshi.e2e.yaml"`. Depois que o `go run ./e2e/webhook-replay` mostrar as quatro linhas com `ok`, `W01` confere os contadores:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -server http://127.0.0.1:8080
```

Ele lê o `/metrics`, que um servidor do time recusa sem um token: ponha um token de API com o escopo `metrics` em `MITOSHI_E2E_TOKEN`. Um servidor provisório sem um login de verdade não tem nenhum para dar, e ali as quatro linhas com `ok` são a prova.

#### Repita com curl as entregas no formato real

`e2e/webhook-replay/testdata/github/` tem uma entrega para cada ação tratada, tirada de entregas reais de `versatile-sh/mitoshi` em 20 de dezembro de 2026 ([lista](../../e2e/webhook-replay/testdata/github/README.md)). O `go test ./internal/server` repete cada uma com uma assinatura válida e com uma errada. À mão, com um servidor iniciado com `MITOSHI_WEBHOOK_SECRET`:

```sh
F=e2e/webhook-replay/testdata/github/workflow_run.completed.json
SIG="sha256=$(openssl dgst -sha256 -hmac "$MITOSHI_WEBHOOK_SECRET" -r < "$F" | cut -d' ' -f1)"
curl -si http://127.0.0.1:8080/api/webhook -H "X-GitHub-Event: workflow_run" -H "X-GitHub-Delivery: $(uuidgen)" -H "X-Hub-Signature-256: $SIG" --data-binary @"$F"
```

Uma assinatura válida recebe `202`; mude um caractere de `SIG`, e a resposta é `401`. Para que uma entrega seja aplicada, o repositório dela (`octo-org/octo-repo`, `Codertocat/Hello-World`) tem de estar na lista `repos` do servidor.

Conferência ao vivo feita em 20 de dezembro de 2026: o `gh webhook forward` para um `mitoshi serve` local entregou 44 eventos reais de `versatile-sh/mitoshi`, todos respondidos com `202`. Uma repetição com `curl` e um `X-Hub-Signature-256` válido recebeu `202`, e uma com a assinatura errada recebeu `401`.

`W01` fica em SKIP enquanto os contadores não mudam. As falhas de entrega de um GitHub App (`webhook_failed`, OPS001) precisam de um App de verdade e não fazem parte deste kit; os casos deduzidos (`runner_offline`, `queued_too_long`) do passo 7 fazem.

### 9. A medição do custo do sampler

```sh
gh workflow run e2e-overhead -R "$REPO"
```

Dois jobs rodam o mesmo trabalho fixo (SHA-256 em todos os núcleos), cinco vezes cada um, um com o sampler e outro sem. O job `report` escreve uma tabela no resumo da etapa dele:

- mediana, média e desvio padrão da duração em cada modo;
- a diferença entre as medianas da duração, em milissegundos e em porcentagem;
- a CPU que o próprio sampler gastou (em segundos e em porcentagem da duração medida) e o pico de memória dele, tirados do campo `overhead` da última medição;
- um aviso quando os dois jobs rodaram em modelos de CPU diferentes, porque então a diferença traz o ruído das máquinas. Rode de novo até que sejam iguais.

A entrada `budget-pct` faz o relatório falhar acima de uma porcentagem; `0` só relata. A conferência `S05` do `verify` aplica à execução principal um limite à parte (no início, a CPU do sampler em 5% da duração do job, opção `-overhead-budget-pct`). Nenhum dos dois números é um resultado medido: defina os limites depois da primeira execução real.

### 10. A tabela completa

Com todos os ids em mãos:

```sh
go run ./e2e/verify -repo "$REPO" -run "$RUN" -attempt 1 -config -rerun \
  -slow-run "$SLOW" -pr "$PR" -cancel-run "$CANCEL" -offline-run "$OFFLINE" \
  -sink http://127.0.0.1:9099 -server http://127.0.0.1:8080
```

Acrescente `-base` e `-bearer-env` (uma variável que guarda um token) quando o Mitoshi não é o `serve` local.

## Os coletores da interface

O coletor do [guia da interface](guide/30-interface-and-accessibility.md) é um arquivo para duas ferramentas. `e2e/interface` tem uma página pequena (uma tabela, uma janela de diálogo, uma shadow root, um frame) e os mesmos quatro testes para Playwright e para Cypress. O `node extract.js` tira os arquivos do guia, então o workflow roda exatamente o que um leitor copia.

```sh
gh workflow run e2e-interface -R "$REPO"
```

- `cypress` e `playwright` rodam um arquivo de testes em cada uma de duas máquinas e enviam `interface-<tool>-<shard>`.
- `check` lê os quatro artefatos com o leitor do Mitoshi. As duas ferramentas têm de ter escrito os mesmos controles, os mesmos usos pelos mesmos testes, posições com no máximo 12 px de diferença e uma tela que nenhum teste abriu. Sem os arquivos da segunda máquina, ela tem de aparecer como ausente.
- `cost` roda um teste curto do Cypress 40 vezes, três vezes sem o coletor e três com ele, e escreve as medianas no resumo da etapa dele.

A execução também é uma para olhar: abra-a no Mitoshi e escolha Tests e depois Interface.

A metade do Playwright também roda na sua máquina, a partir de `e2e/interface`: `npm install`, `node extract.js`, `npx playwright test --shard=1/2` e `2/2`. Mova os arquivos de cada shard para `<folder>/interface-playwright-<shard>/` e rode `MITOSHI_INTERFACE_PROOF=<folder> go test -v ./e2e/interface -run /playwright`.

O exemplo não tem uma checagem de acessibilidade, porque as licenças do axe e do pa11y não servem para este repositório.

## Como ler o resultado

```text
ID   STATUS  CHECK                                   DETAIL
R01  PASS    run completed with every expected job   18 jobs, conclusion failure
...
41 PASS, 0 FAIL, 0 SKIP
```

O código de saída é `0` só quando todas as conferências passaram, `1` quando alguma falhou e `3` quando nada falhou, mas algo foi pulado: uma conferência pulada não é uma que passou, e ela diz qual opção ou passo falta.

| Conferência | Precisa de | O que espera |
| --- | --- | --- |
| R01 | `-run` | a execução terminada, com os nomes dos 18 jobs |
| R02 | | as porcentagens das etapas de `shards (4)` somam cerca de 100, `Run shard 4` com pelo menos 30% |
| R03 | | grupo `shards`: 4 jobs, desigual, razão de pelo menos 1,5, o ideal abaixo do máximo |
| R04 | | PAR001 definitivo, com uma economia acima de 0 diante do ideal |
| R05 | | RES002 só em `CPU burn`, RES003 só em `Memory alloc` |
| R06 | `-slow-run` | `Run shard 1` cerca de 20 s mais lento, com o veredito `worse` na tendência |
| S01 a S04 | | CPU de pelo menos 60% e saturação `cpu`; pico de memória de pelo menos 85% e saturação `memory`; pelo menos 400 MB escritos; a etapa parada fica quieta |
| S05 | | pelo menos 10 medições, `seq` crescente, `yes` entre os processos mais pesados, `overhead` presente e abaixo do limite |
| S06, S07 | | um perfil de processos com pelo menos 1 segundo de CPU; tarefas, entre elas `TestBurn` |
| D01 a D06 | | uma falha diagnosticada para cada caso, com o tipo, a ferramenta e o texto esperados |
| D07 | | `ci-ok` falha com o tipo `gate` e pelo menos 3 falhas que vieram antes |
| D08 | `-rerun` | a falha de `flaky` marcada como instável, com FAIL007 |
| D09 | | FAIL001 a FAIL005 presentes |
| D10 | `-cancel-run` | uma falha por cancelamento que cita o grupo de concorrência |
| D11 | `-offline-run` | `runner_offline` ou `queued_too_long`, OPS002 |
| G01 | | as linhas do grafo de `prepare` para os jobs e dos jobs para `ci-ok`, com pelo menos 3 níveis |
| X01 | | o log do job, o log da etapa e um pedido com `Range` (206) |
| X02 | | o valor mascarado é `***`, nenhum segredo e nenhum texto com a forma de um token |
| X03 | | o prompt de correção para a IA tem o teste e o job que falharam, dentro do tamanho máximo e sem segredos; a exportação em Markdown tem PAR001 |
| A01 a A03 | | a linha na lista de execuções, as etapas nas tendências, o cartão da visão geral |
| P01 | `-pr` | o resumo dos checks e a lista concordam, estado `failure` |
| W01 | `-server` | os contadores de webhooks accepted, bad_signature e duplicate mudaram |
| K01 | `-sink` | o webhook assinado, o Slack e o destino genérico receberam uma entrega cada um |
| C01 | | todas as funções ligadas; com `-config`, três destinos que mostram só o host `127.0.0.1` |
| C02 | `-config` | ORG001 (regra), `EXT:e2e` (externo), REL003 em um job de um shard (limite baixado) |
| L01 a L05 | `-live` | a execução vista em andamento, a porcentagem das etapas mudando, medições enquanto ela roda, a previsão do fim e um achado provisório, pelo menos 3 eventos da transmissão |

## O gravador dos testes de navegador

`e2e/replay` é uma loja pequena com um teste do Cypress que falha três vezes, um que passa quando é tentado de novo e um que passa. O `node extract.js` tira a configuração, o arquivo de suporte e o arquivo de apoio de [Resultados dos testes](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test) e de [REPLAY.md](REPLAY.md), então a execução comprova o que uma pessoa copia.

```sh
gh workflow run e2e-replay -R "$REPO"
```

- `cypress` roda os três testes no Electron, no Chrome e no Firefox e envia `replay-cypress-<browser>`. O Cypress termina com 1, um teste com falha, e é isso que a etapa espera.
- `other` grava a mesma página com Selenium, WebdriverIO e Puppeteer e envia `replay-other`.
- `check` abre cada gravação com o leitor do Mitoshi. O teste que falhou tem de ter uma gravação de cada tentativa, o segundo, duas, e o terceiro, nenhuma; as etapas, a página da falha, o console, as requisições e o código têm de estar lá, e o código de segurança que o teste digita, não.
- `cost` roda um teste curto 40 vezes, três vezes sem o gravador e três com ele, e escreve as medianas no resumo da etapa dele.

A execução também é uma para olhar: abra-a no Mitoshi, escolha Tests, o teste que falhou e depois Replay.

O job `other` também roda na sua máquina com o Chrome, a partir de `e2e/replay`: `CYPRESS_INSTALL_BINARY=0 npm install`, `node extract.js`, `node server.js &`, `node other.mjs selenium webdriverio puppeteer`. Mova `results` para `<folder>/replay-other` e rode `MITOSHI_REPLAY_PROOF=<folder> go test -v ./e2e/replay -run Other`.

## Limpeza

```sh
kill %1 %2
rm -rf /tmp/mitoshi-e2e-store /tmp/mitoshi
gh pr close "$PR" -R "$REPO" --delete-branch
```

Cancele o que ainda estiver na fila (`gh run list -R "$REPO" --status queued`). Os artefatos vencem depois de 7 dias.

## O que isto não comprova

- Os valores são plausíveis, e não exatos: as etapas de carga comprovam a detecção e a saturação, e não a precisão diante de um medidor externo.
- O caso da falta de memória é um fim forçado por um sinal, então ele comprova a classificação, e não a medição da memória sob pressão de verdade (`Memory alloc` faz isso).
- `lint-fail` e `tsc-fail` comprovam os leitores com formatos reais de saída, e não as ferramentas.
- Runners Windows, o GitHub Enterprise Server e as falhas de entrega de um GitHub App ficam de fora.
- As imagens de comparação dos [plugins do Cypress](guide/27-end-to-end-tests.md#compare-screenshots-in-cypress) estão comprovadas com as pastas e os nomes da documentação de cada plugin (`internal/e2ereport/visual_test.go`), ainda não com uma execução no GitHub. Essa execução precisa de um teste visual que falhe para cada plugin, com a pasta dele enviada ao lado de `cypress/results`; cada teste tem então de abrir com as próprias três imagens.
- Só o `e2e-synthetic` rodou no GitHub até agora, uma vez, em 22 de dezembro de 2026: os jobs Linux dele terminaram em três minutos, e o `darwin` foi cancelado depois de esperar 15 minutos por um runner macOS, então o sampler no macOS ainda não foi comprovado ali. Os outros workflows não rodaram, e as conferências e os limites do `verify` foram escritos a partir do código e da documentação: a primeira passada completa decide quais expectativas precisam de ajuste.
