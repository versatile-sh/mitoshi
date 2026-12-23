# Referência da configuração

<!-- description: Todas as chaves do mitoshi.yaml e do servidor do time: limites, custo, regras, destinos, exportações, testes, selos, GitHub e extensões. -->

O Mitoshi funciona sem nenhuma configuração. Acrescente um `mitoshi.yaml` (ou `.json`) à raiz do repositório, ou passe qualquer arquivo com `--config`, para ajustar os detectores, escrever as suas regras, ligar detectores externos, enviar avisos e montar o quadro.

- O `serve`, o `watch` e o `analyze` leem `--config <file>`; sem ele, usam `mitoshi.yaml`, `.yml` ou `.json` na pasta em que rodam, quando há um.
- O `server` lê o caminho na chave `actions_config` do arquivo JSON dele (ele já usa `--config` para esse arquivo).
- Para o editor completar as chaves, aponte-o para o [`config.schema.json`](../config.schema.json).
- A leitura é estrita. Uma chave desconhecida, um tipo errado ou um valor inválido impede o início, e cada problema aparece como `file:line: message`.
- O YAML aceito é uma parte da linguagem: mapas e listas em bloco, `{}` e `[]` em linha (também em várias linhas), textos simples e entre aspas simples ou duplas, e comentários. Âncoras, tags, textos em bloco (`|`, `>`) e tabulações são recusados. Um valor que começa com `>` ou `|` tem de estar entre aspas. O JSON é aceito como está.

## Uma mudança vale na hora

O `mitoshi serve` e o `mitoshi server` acompanham o arquivo. Uma mudança salva vale cerca de dois segundos depois, sem reiniciar, e uma página aberta continua aberta. `kill -HUP <pid>` lê o arquivo na hora, mesmo quando nada nele parece ter mudado. Os outros comandos o leem uma vez, quando iniciam.

- Uma execução aberta é analisada de novo na hora, e uma mais antiga, quando a página dela é aberta. Insights conta como não lida uma execução que foi analisada antes da mudança: as mais novas que tinham achados são analisadas de novo quando a página abre, as outras, quando você pede mais a ela. Até lá, a lista de execuções diz quantos achados uma execução tinha antes. O motivo de uma falha não depende deste arquivo, então as falhas ficam.
- Tudo é conferido antes que algo mude. Um arquivo com um erro não muda nada: a última configuração certa continua valendo, e o log e Settings indicam cada linha errada.
- O que uma chave segurava antes é solto. Um destino que saiu não envia mais nada, uma exportação que saiu para, e um repositório que saiu de `repos` não é mais seguido, a não ser que `--repo` o indique.
- Um destino novo só fica sabendo das execuções que terminam depois que ele apareceu, então uma mudança nunca repete o passado. Um alerta aberto por um destino `pagerduty`, `opsgenie` ou `incident_io` ainda é fechado depois que o destino mudou, desde que ele mantenha o `name`.
- Uma opção da linha de comando vale mais que o arquivo: `--fast`, `--slow`, `--sync`, `--github-budget` e `--repo`. Quando muda uma chave que uma opção substitui, o log e Settings dizem isso.
- Em um servidor do time que guarda as configurações no banco, as [seções guardadas](#mode-and-settings) valem onde já valem no início: em uma seção que o arquivo não define.
- As variáveis de um processo não mudam enquanto ele roda. Para um segredo que é trocado sem reiniciar, indique um arquivo com a forma `*_file` da chave: ele é lido de novo para cada mensagem.
- Cada mudança aplicada é uma linha `settings.file` no registro de auditoria, com os nomes das chaves e o SHA-256 do arquivo.

Estas esperam por um reinício, e o log e Settings dizem isso:

| Chave | Por quê |
| --- | --- |
| `github.actions.write`, `github.actions.approve` | o token de acesso do painel e as rotas dele que escrevem são criados no início |
| `polling.sync` | as consultas ao GitHub são preparadas no início |
| Todas as chaves do arquivo do próprio servidor (`mitoshi server --config`) | ele é lido no início; o arquivo que `actions_config` indica é acompanhado |

Um editor pode escrever no próprio arquivo ou trocá-lo por outro, e o arquivo pode aparecer depois do início ou ser um link simbólico, então um volume de um ConfigMap do Kubernetes é acompanhado. O Kubernetes não atualiza um arquivo montado com `subPath`. Um processo iniciado em um terminal ainda para quando esse terminal fecha, que é o que o mesmo sinal quer dizer ali; um serviço, um contêiner e o `nohup` continuam rodando.

## Exemplo

```yaml
thresholds:
  PAR001: { ratio: 1.5, gap_s: 45 }
  REG001: { pct: 25 }
disable: [PAR004]

rules:
  - id: ORG001
    title: "Docker build without cache"
    when: { step_name: "(?i)docker build", duration_s: ">120" }
    severity: medium
    action: "Use cache-from"

sinks:
  - { type: webhook, url_env: MITOSHI_HOOK_URL, on: [failure, regression] }
  - { type: slack, url_env: MITOSHI_SLACK_URL, on: [failure, "finding:high"] }
  - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }

exports:
  prometheus: { enabled: true }

dashboard:
  panels:
    - { id: runs, type: runs, span: 8 }
    - { id: trend, type: trend, repo: acme/app, span: 4 }

features: { prs: true, logs: true, diagnosis: true, graph: true, cards: true }

repos: [acme/app]
polling: { fast_s: 3, slow_s: 15, reconcile_s: 600, idle_max_s: 300, hook_window_s: 900, sync: on-demand }
```

## thresholds (limites)

`thresholds.<DETECTOR>.<key>` troca um número. Uma chave que você deixa de fora fica com o valor do início, e um arquivo sem `thresholds` não muda nada.

| Detector | Chaves | No início |
| --- | --- | --- |
| PAR001 divisão desigual | `ratio` (>= 1), `gap_s` (> 0) | 1.25, 30 |
| PAR004 uma etapa longa | `ratio` (0 a 1), `min_s` (>= 0) | 0.5, 120 |
| PAR006 espera por uma máquina | `min_s` (> 0) | 60 |
| QUE001 esperas longas, dos 5% mais lentos dos jobs | `p95_s` (> 0), `min_jobs` (inteiro, >= 1) | 120, 3 |
| REL003 perto do limite de tempo | `ratio` (0 a 1) | 0.85 |
| REG001 mais lento que o de costume | `pct`, `min_s`, `history_runs` (inteiro, de 1 a 100) | 15, 20, 10 |
| REG001, gravidade alta | `high_s`, `high_pct`, `high_pct_s` (> 0) | 300, 100, 60 |
| REG001, gravidade média | `medium_s`, `medium_pct`, `medium_pct_s` (> 0) | 120, 50, 20 |
| CST001 custo | `budget_usd` (>= 0, 0 desliga) | 0 |
| CAC001 custo do cache | `step_min_s`, `total_min_s` (>= 0) | 30, 60 |
| RES001 máquina parada | `min_job_s` (>= 0), `cpu_avg_pct` (0 a 100), `min_cores` (inteiro, >= 1) | 120, 25, 4 |
| SET001 preparação demorada | `share` (0 a 1), `min_job_s` (>= 0) | 0.25, 60 |
| qualquer detector | `min_saving_s`: descarta os achados que economizam menos segundos (os de economia desconhecida ficam) | desligado |

Um job ou uma etapa mais lenta que o de costume recebe a gravidade pelo tempo que perdeu, o de agora menos o de costume, e a porcentagem só ajuda:

- `high` quando perdeu `high_s` segundos ou mais, ou quando levou pelo menos `high_pct` por cento a mais que o de costume e perdeu `high_pct_s` segundos ou mais.
- `medium` pelos mesmos dois caminhos, com `medium_s`, ou `medium_pct` e `medium_pct_s`.
- `low` para o resto do que passa de `pct` e `min_s`.

Assim, uma etapa que foi de 2 s para 47 s é `medium`, e um job que perdeu dez minutos com 40% é `high`.

RES002, RES003 e RES004 (máquina no limite), PAR002 e PAR005 ainda não têm um número para ajustar: só aceitam `min_saving_s`, e `disable` os desliga. Um detector ou uma chave desconhecida é um erro que lista as chaves permitidas. `disable` aceita ids de detectores, também os das suas regras e dos detectores externos.

## cost (custo)

```yaml
cost:
  prices:
    ubuntu-latest: 0.006
    my-gpu-runner: 0.4
```

`cost.prices` dá a cada rótulo de runner (sem diferença entre maiúsculas e minúsculas) um preço em dólares por minuto cobrado, no lugar do preço de tabela do GitHub que entra no `cost_usd` das execuções e da visão geral. A chave de uma família (`linux`, `windows`, `macos`) dá o preço dos runners dessa família sem um tamanho no nome. Runners próprios custam 0, a não ser que um dos rótulos deles tenha um preço. Os valores têm de ser >= 0. A visão geral, a lista de execuções e os detectores (`cost_usd`, os achados CST e PAR005) leem esses preços por `internal/cost`. A página [custo de CI](guide/25-ci-cost.md) não os lê: ela usa a tabela de preços que se edita em Settings, que começa com os mesmos preços de tabela abaixo.

### O orçamento do mês

`cost.budget` diz quanto um mês do calendário pode custar, em dólares e em UTC. A página [custo de CI](guide/25-ci-cost.md) compara com ele o gasto do mês e a previsão.

```yaml
cost:
  budget:
    monthly_usd: 400
    repos:
      acme/shop: 120
```

| Chave | Significado |
| --- | --- |
| `monthly_usd` | Todos os repositórios juntos, de 0 a 10000000. 0 é sem orçamento |
| `repos` | Os orçamentos de repositórios sozinhos, por `owner/name`. Eles são comparados com o gasto daquele repositório e não se somam a `monthly_usd` |

Um administrador pode definir o mesmo orçamento na página. O que é salvo ali vale mais que o arquivo, porque fica guardado com a tabela de preços e tem versões. É um número para olhar: nada para quando ele é atingido. O orçamento de uma execução só é o limite `budget_usd` do [CST001](#thresholds).

### Os preços de tabela

Se você não trocar nada, um minuto cobrado custa o preço de tabela do runner no GitHub, conferido em 18/12/2026 em https://docs.github.com/en/billing/reference/actions-runner-pricing (dólares por minuto, sem os descontos de repositórios públicos):

| Runner | 2 núcleos | 4 | 8 | 16 | 32 | 64 | 96 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Linux x64 | 0.006 | 0.012 | 0.022 | 0.042 | 0.082 | 0.162 | 0.252 |
| Linux arm64 | 0.005 | 0.008 | 0.014 | 0.026 | 0.050 | 0.098 | não há |
| Windows x64 | 0.010 | 0.022 | 0.042 | 0.082 | 0.162 | 0.322 | 0.552 |
| macOS | 0.062 standard | 0.077 large | 0.102 xlarge | | | | |

Os runners Windows arm64 têm o preço do Windows x64.

## rules (regras)

Uma regra vira um detector. Nenhum código roda.

| Campo de `when` | Significado |
| --- | --- |
| `step_name`, `job_name` | Expressão regular RE2, procurada em qualquer parte do nome (no máximo 256 caracteres) |
| `conclusion` | um valor ou uma lista: `success`, `failure`, `cancelled`, `skipped`, `timed_out`, `neutral` |
| `duration_s` | os segundos da etapa, ou os do job em uma regra de job |
| `pct_of_job` | os segundos da etapa divididos pelos do job, vezes 100 (só em uma regra de etapa) |
| `cpu_p95`, `mem_peak_pct` | das medições do runner, dentro do tempo da etapa (ou do job inteiro em uma regra de job); uma regra que os usa precisa de medições |
| `queue_s` | os segundos que o job esperou por um runner |

Os campos de número aceitam uma comparação entre aspas: `">120"`, `">=10"`, `"<5"`, `"<=5"`, `"=="`, `"!="`. Um número sozinho é um erro. Todos os campos de um `when` precisam ser verdade.

Uma regra é de etapa quando usa `step_name` ou `pct_of_job`, senão é de job. O `id` tem de começar com uma letra maiúscula e não pode ser igual ao de um detector embutido. `severity` é `critical`, `high`, `medium`, `low` ou `info`. Os achados trazem `"source": "rule"`.

## detectors (detectores externos)

```yaml
detectors:
  - exec: ./tools/my-detector
    args: ["--strict"]
    id: EXT:mine
```

- O programa recebe uma linha JSON na entrada: `{"schema":"mitoshi/external/1","run":...,"history":[...],"samples":{...},"now":...,"config":...}` (os tipos de `internal/model`).
- Um job com `"kept":true` rodou em [uma tentativa anterior](../CONTRACT.md#the-jobs-of-a-run-that-was-started-again) da execução: deixe-o fora de qualquer soma.
- Ele imprime um objeto JSON de achado por linha da saída (`target`, `title` e `severity` são obrigatórios; campos desconhecidos são recusados).
- Ele tem 5 s, no máximo 1 MiB de saída e no máximo 500 achados. Sem shell. O ambiente só tem `PATH`, `LANG`, `LC_ALL`, `TZ` e `MITOSHI_EXTERNAL=1`; nenhum token chega a ele.
- Os achados são marcados com `"source": "external"`; links e parâmetros de ações são descartados, os textos são cortados, e os ids são calculados de novo.
- Um tempo esgotado, um código de saída diferente de zero ou uma saída inválida gera um achado `info` que diz por quê, e nenhuma outra saída daquela execução. Os resultados ficam em cache para cada entrada diferente.
- Um `exec` relativo com uma barra é procurado a partir da pasta do arquivo de configuração.
- Detectores externos só rodam a partir de um arquivo passado com `--config`. Um arquivo encontrado pelo nome na pasta em que o comando roda e que os declara é recusado, então clonar um repositório nunca roda os programas dele.

## sinks (destinos dos avisos)

Os lugares que ficam sabendo de uma execução. Na interface eles se chamam **Destinations** (destinos).

| Chave | Significado |
| --- | --- |
| `type` | `webhook` (JSON assinado), `slack` (um incoming webhook, `{"text": ...}`), `teams` (um cartão, veja [Microsoft Teams](#microsoft-teams)), `generic` (JSON sem assinatura), ou as ferramentas de incidentes `incident_io`, `pagerduty` e `opsgenie` (veja [EXPORT.md](EXPORT.md#incident-tools)) |
| `url_env` | o nome da variável de ambiente que tem o endereço. O endereço é um segredo e não pode ser escrito no arquivo. Tem de ser `https` (`http` só na própria máquina). Opcional para `pagerduty` e `opsgenie`, que já têm um |
| `url_file` | no lugar de `url_env`: o caminho de um arquivo que só tem o endereço, a partir do arquivo de configuração. Ele é lido de novo para cada mensagem, então o endereço pode ser trocado enquanto o servidor roda. `token_file`, `routing_key_file` e `secret_file` fazem o mesmo para as chaves abaixo |
| `token_env` | `incident_io` e `opsgenie`: a variável com o token da API, obrigatória |
| `routing_key_env` | `pagerduty`: a variável com a routing key da Events v2, obrigatória |
| `secret_env` | só para webhook: a variável com o segredo da assinatura, no início `<url_env>_SECRET`. Um webhook com `url_file` não tem um valor do início: indique `secret_env` ou `secret_file`. O servidor não inicia quando o segredo está vazio |
| `on` | `failure` (a execução falhou ou esgotou o tempo), `regression` (um achado REG001), `finding:<severity>` (um achado dessa gravidade ou acima), `broken_test` e `flaky_rate:<0-99>` (veja [testes de navegador](#browser-tests)); no início `failure` |
| `repos` | os repositórios sobre os quais o destino é avisado, no máximo 200: `owner/name`, ou `owner/*` para todos os de um dono. Sem isso, o destino recebe todos os que o servidor segue, seja de que organização forem. Uma lista vazia é um erro |
| `name` | o rótulo nos logs e na interface; dois destinos não podem ter o mesmo |

Um servidor que segue várias organizações as separa com `repos`: uma execução nunca chega a um destino que não cita o repositório dela, e não conta para o que esse destino faz o Mitoshi ler.

```yaml
sinks:
  - { type: slack, url_env: ACME_SLACK_URL, on: [failure], repos: ["acme/*"] }
  - { type: slack, url_env: BETA_SLACK_URL, on: [failure], repos: [beta/shop, beta/api] }
```

A entrega:

- Uma execução avisa quando termina, tenha alguém aberto a execução ou não. Um `serve` local só lê o GitHub quando alguém pede, se você não mudar nada, e ali só avisam as execuções que alguém abre; `--sync background` avisa sobre todas. Como terminou uma [execução seguida](#followed-runs) é dito nos dois modos.
- Só avisam as execuções que terminam depois que o processo iniciou, cada evento uma vez por destino e tentativa de execução, então um reinício não repete o passado.
- Enquanto a [parte do limite do GitHub](#a-completed-run) está acabando, uma execução que falhou e que ninguém abriu ainda avisa, com o que a lista do GitHub diz dela. Os achados dela então não são lidos: o corpo leva `"findings_unread": true`, e `regression` e `finding:<severity>` não enviam nada por ela.
- A análise nunca espera por um destino: os eventos vão para uma fila limitada por destino e são descartados quando ela está cheia.
- Até 4 tentativas, com esperas de 1 s, 2 s e 4 s (`Retry-After` é respeitado, até 30 s), em erros de rede, 408, 425, 429 e 5xx; os outros 4xx são definitivos. Redirecionamentos não são seguidos. Cada tentativa tem um limite de 10 s.
- Os logs citam o destino, nunca o endereço.
- O [`analyze`](guide/10-cli-tui-mcp.md#analyze) avisa os destinos sobre a execução que ele leu quando roda em um job do GitHub Actions; `--notify=false` impede isso. Digitado à mão ele não avisa ninguém, a não ser que você acrescente `--notify`.

O corpo do webhook (`mitoshi/notify/1`):

```json
{"schema":"mitoshi/notify/1","event":"failure","sent_at":"2026-12-18T12:00:00Z",
 "run":{"repo":"acme/app","id":7,"attempt":1,"workflow":"ci","branch":"main","conclusion":"failure","url":"https://github.com/acme/app/actions/runs/7"},
 "findings":[{"id":"FAIL001:ab12cd34","detector":"FAIL001","severity":"high","title":"...","target":"build/2"}]}
```

`broken_test` e `flaky_rate` acrescentam uma chave cada um, e os `findings` deles ficam vazios:

```json
"broken_tests":{"total":1,"tests":[{"id":"9f86d081884c7d659a2feaa0c55ad015","framework":"playwright","spec":"tests/pay.spec.ts",
  "title":"checkout › pays by card","project":"chromium","url":"https://mitoshi.example.com/tests/results/acme/app/test/9f86d081884c7d659a2feaa0c55ad015",
  "failing_since":{"run_id":6,"attempt":1,"sha":"0a1b2c3d4e5f60718293a4b5c6d7e8f901234567","at":"2026-12-18T10:00:00Z"}}]}
"flaky_rate":{"percent":22,"above":20,"flaky_runs":11,"runs":50,"total":1,"tests":[{"id":"...","framework":"playwright","spec":"...","title":"...","flaky_runs":9}]}
```

`tests` tem no máximo dez itens, e `total` conta todos. `url` está presente quando o servidor tem um `public_url`, e `project`, quando o teste tem um.

`followed` diz como terminou uma [execução seguida](#followed-runs); os `findings` dele também ficam vazios:

```json
"followed":{"number":1117,"started_at":"2026-12-22T21:10:00Z","ended_at":"2026-12-22T21:31:40Z","duration_s":1300,"jobs_total":28,"jobs_failed":1,
  "first_failure":"test (28), step Run the tests","page":"https://mitoshi.example.com/run/acme/app/50322554217/1"}
```

`first_failure` está presente quando um job falhou, e `page` é o endereço da execução neste Mitoshi.

Os cabeçalhos: `X-Versatile-Event`, `X-Versatile-Delivery` (o mesmo valor em cada nova tentativa, use-o para reconhecer uma repetição), `X-Versatile-Timestamp` (segundos Unix) e `X-Versatile-Signature: sha256=<hex>`, o HMAC-SHA256 de `<timestamp>.<body>` com o segredo. Confira em tempo constante e recuse horas antigas:

```go
ok := notify.Verify(secret, r.Header.Get("X-Versatile-Timestamp"), body, r.Header.Get("X-Versatile-Signature"))
```

### Testes de navegador

`broken_test` e `flaky_rate:<0-99>` olham os [testes](guide/27-end-to-end-tests.md) da branch padrão. Eles são enviados quando os resultados de uma execução são guardados, então chegam depois do `failure` da mesma execução.

- `broken_test` é enviado quando um teste quebra: ele falhou em pelo menos as duas últimas execuções da branch padrão que o rodaram, depois de uma em que passou. As execuções que falham depois disso não enviam nada; a próxima mensagem sobre o mesmo teste precisa de uma em que ele passe e de mais duas em que falhe.
- `flaky_rate:20` é enviado quando mais de 20% das 50 execuções mais novas tiveram um teste instável. Só contam as execuções que conseguem dizer isso (um arquivo JUnit não conhece novas tentativas), e são precisas 20 delas. Ele é enviado quando a taxa passa do número e não estava acima dele em nenhuma das 20 execuções anteriores, então uma taxa que oscila em volta do número envia uma mensagem só. Uma taxa que já está acima do número quando você acrescenta o evento não envia nada até ter descido.
- Uma execução envia no máximo uma mensagem por evento e por destino. Ela cita até dez testes, em `flaky_rate` os que foram instáveis em mais execuções, e diz quantos outros há.
- Um teste em [quarentena](../CONTRACT.md#quarantine-of-tests) nunca é avisado como quebrado, e uma execução em que só testes assim foram instáveis conta como uma sem nenhum.
- O que já foi enviado se deduz dos resultados guardados, então um reinício não repete nada. As execuções que um servidor recupera depois de ficar desligado contam aqui, ao contrário do que vale para os outros eventos. Sem um armazenamento que dure (`--store memory`), as execuções que terminaram antes do início são só o histórico das próximas.
- Uma execução cujos resultados são lidos mais de 6 horas depois de ela terminar é guardada e não envia nada. Enquanto a parte do limite do GitHub está acabando, os resultados de uma execução não são lidos, e ela não conta para nada aqui.
- Nenhum dos dois eventos custa uma requisição ao GitHub: os resultados são lidos e guardados de qualquer jeito.

### Execuções seguidas

Quem [segue uma execução](../CONTRACT.md#following-a-run) pode escolher destinos que ficam sabendo como ela termina. A mensagem diz o resultado, o workflow, quanto tempo a execução levou e qual job falhou primeiro, e traz os links para a execução no Mitoshi e no GitHub.

- Ela só vai para os destinos escolhidos, diga o `on` deles o que disser, e `on` não pode citá-la: seguir é o pedido de uma pessoa para uma execução.
- Um destino pode ser escolhido quando recebe o repositório da execução. As ferramentas de incidentes (`incident_io`, `pagerduty`, `opsgenie`) não podem: o fim de uma execução não é um incidente.
- Ela também é enviada em um servidor que só lê o GitHub quando alguém pede.
- Sai uma mensagem para cada destino e tentativa de execução, seja quem for que escolheu o destino, também depois de um reinício e com várias réplicas. Quando ela não pode ser entregue, é tentada de novo a cada cinco minutos por uma hora, e o painel diz isso a quem segue a execução.

### Microsoft Teams

`teams` envia um [Adaptive Card](https://learn.microsoft.com/en-us/microsoftteams/platform/webhooks-and-connectors/how-to/connectors-using) a um webhook do aplicativo Workflows. No Teams, abra o menu do canal, escolha **Workflows**, pegue o modelo **Send webhook alerts to a channel**, salve-o e copie o endereço do webhook para a variável que `url_env` indica. O modelo tem de ser o que aceita um pedido de qualquer um que tenha o endereço: o Mitoshi não faz login em nada.

```yaml
sinks:
  - { type: teams, url_env: MITOSHI_TEAMS_URL, on: [failure, broken_test, "flaky_rate:20"] }
```

- O endereço leva a própria chave, então trate-o como uma senha. O endereço de um conector do Office 365 (`*.webhook.office.com`) impede o início, com uma mensagem, porque a Microsoft os aposentou em maio de 2026.
- Uma mensagem tem no máximo 28 KB. Um cartão que seria maior cita menos testes e conta o resto.
- Os nomes de testes, workflows e branches são texto simples no cartão: o Markdown neles não é interpretado. Um link só é feito de um endereço `https`.
- Uma resposta 2xx quer dizer que o fluxo aceitou a mensagem. O que ele faz com ela está no histórico dele no Power Automate.

## exports (exportações)

A exportação de dados do CI para o Prometheus e para coletores OTLP, desligada até você a declarar. O `serve` e o `server` a leem. Como os detectores externos, `exports` e os destinos com um `token_env` ou um `routing_key_env` são recusados em um arquivo encontrado pelo nome na pasta em que o comando roda; passe o arquivo com `--config`. Como configurar, as séries e o conteúdo dos envios estão em [EXPORT.md](EXPORT.md).

| Chave | Significado |
| --- | --- |
| `prometheus.enabled` | `true` acrescenta as séries `mitoshi_ci_*` a `/metrics` |
| `otlp.endpoint_env` | a variável com o endereço base de um coletor OTLP/HTTP (`https`, ou `http` na própria máquina), obrigatória |
| `otlp.headers_env` | a variável com pares `name=value` separados por vírgulas |
| `otlp.endpoint_file`, `otlp.headers_file` | no lugar das duas acima: o caminho de um arquivo com o mesmo conteúdo, lido de novo para cada envio |
| `otlp.traces`, `otlp.metrics` | os sinais que são enviados, no início `true`, pelo menos um |
| `otlp.batch` | as execuções por envio de traces, de 1 a 1000, no início 64 |
| `otlp.flush_s` | a espera de um lote incompleto, de 1 a 3600, no início 15 |
| `grafana_url` | o endereço do quadro no Grafana (por exemplo, o `mitoshi-ci-fleet` importado); o painel mostra `Open in Grafana` com os filtros da página quando uma exportação está ligada. Um endereço `http` ou `https` sem credenciais, com no máximo 512 caracteres. Não é um segredo e não envia nada |

```yaml
exports:
  prometheus: { enabled: true }
  otlp: { endpoint_env: MITOSHI_OTLP_ENDPOINT, headers_env: MITOSHI_OTLP_HEADERS }
  grafana_url: https://grafana.example.com/d/mitoshi-ci-fleet
```

## tests (testes)

`tests.artifact_globs` lista os padrões de nome dos artefatos (no máximo 16, sem diferença entre maiúsculas e minúsculas, com `*` e `?`) que o Mitoshi lê como relatórios de testes (JUnit XML, TRX, JSON do Jest e do Vitest, TAP, JSON do libtest, `go test -json`, relatórios blob e JSON do Playwright, os [arquivos de resultado do Cypress](guide/27-end-to-end-tests.md#cypress), o `vtc.spec.results` de um shard, uma das partes de uma suíte dividida, de [qualquer ferramenta](guide/27-end-to-end-tests.md#every-other-stack); o formato é reconhecido pelo conteúdo). No início são `["*junit*", "*test-results*", "*playwright*", "*blob-report*", "*cypress*"]`. Só são lidos os artefatos que combinam e não venceram. Os de mais de 20 MiB são lidos por trechos, então só os relatórios dentro deles são transferidos; um que ainda não foi lido fica fora da lista por teste acima de 128 MiB e fora das páginas de ponta a ponta acima de 1 GiB, e a página diz isso.

Os arquivos sobre a [interface e a acessibilidade dela](guide/30-interface-and-accessibility.md) são lidos dos mesmos artefatos e também dos que têm `interface`, `a11y`, `accessib`, `axe` ou `pa11y` no nome, que não precisam de um padrão.

Cada execução terminada custa uma requisição ao GitHub pela lista de artefatos, mais uma por artefato que combina, para guardar em segundo plano os resultados de ponta a ponta, tenha alguém aberto a execução ou não; as páginas de uma execução usam os resultados guardados. Veja em [uma execução terminada](#a-completed-run) quais ficam de fora.

`tests.media` é `on_demand` (no início) ou `off`. Com o primeiro, uma captura de tela, um vídeo ou um trace de um teste de ponta a ponta é buscado no artefato quando uma pessoa com a permissão `export` o abre, e fica em uma pasta privada de no máximo 256 MiB (na pasta de estado do `mitoshi serve`, senão na pasta temporária). `off` não serve nenhum.

`tests.limits` diz quantos testes podem falhar antes que o [status do commit](guide/27-end-to-end-tests.md#a-status-that-a-branch-rule-can-require) do `mitoshi analyze --status` fique vermelho. Cada chave é opcional e é um número inteiro a partir de 0; o status fica verde até esse número.

| Chave | Conta |
| --- | --- |
| `failed` | todos os testes que falharam |
| `new_failed` | os testes que falharam e não falharam na branch de base, e os que ninguém consegue comparar |
| `flaky` | os testes que precisaram de uma nova tentativa |

Sem limites, ou só com `flaky`, qualquer teste que falha o deixa vermelho. Só com `new_failed: 0` passam as falhas que a branch de base já tem. Um limite nunca desculpa dados que faltam: sem um relatório, um shard ou um artefato, o status é vermelho, sejam quais forem os números.

```yaml
tests:
  artifact_globs: ["*junit*", "*test-results*", "*playwright*", "*blob-report*", "*cypress*"]
  media: on_demand
  limits: { failed: 5, new_failed: 0, flaky: 10 }
```

## issues

A página de um teste de ponta a ponta que falhou ou é instável tem **New issue** (nova issue): abre o formulário de uma issue nova com o título e o texto já preenchidos. O GitHub não precisa de configuração e sempre é oferecido, para o repositório da execução. `issues.jira` acrescenta um projeto do Jira.

| Chave | Significado |
| --- | --- |
| `site` | O endereço https do Jira, com o caminho quando ele tem um |
| `project` | O número (`id`) do projeto, não a chave dele |
| `issue_type` | O número (`id`) do tipo de issue |
| `repos` | Opcional. Os repositórios a que esse projeto serve, como `owner/name` ou `owner/*`; sem isso, todos. O primeiro item que cobre um repositório é o oferecido |

```yaml
issues:
  jira:
    - { site: "https://jira.example.com", project: 10000, issue_type: 10004, repos: ["acme/*"] }
```

- O Mitoshi só monta o endereço. Ele não tem nenhuma credencial de um sistema de issues e não chama nenhum: uma pessoa lê o texto e o envia na própria sessão.
- Para achar os dois números, abra `<site>/rest/api/2/issue/<KEY-1>?expand=names` com uma issue que existe e leia `fields.project.id` e `fields.issuetype.id`.
- O endereço é o de um [artigo da Atlassian](https://confluence.atlassian.com/jirakb/how-to-create-issues-using-direct-html-links-in-jira-159474.html), e a Atlassian não dá suporte a ele: o artigo é para o Jira Data Center antes da versão 9.0, as versões mais novas o desligaram, e o Jira Cloud não promete nada sobre ele. Teste uma vez com o seu. Onde o formulário abre vazio, **Copy the text** (copiar o texto), no mesmo menu, tem o texto inteiro.
- Como `exports`, `issues` é recusado em um arquivo encontrado pelo nome na pasta em que o comando roda; passe o arquivo com `--config`.

## badges (selos)

`badges` abre uma imagem por repositório a qualquer um que tenha o endereço, **sem login**: como terminaram os testes de navegador da execução mais nova, em `/badge/<owner>/<repo>.svg`, para um README. Não há nenhuma até um repositório ser listado aqui.

| Chave | Significado |
| --- | --- |
| `repo` | Um repositório, como `owner/name`, que este servidor segue. Não existe `owner/*`: cada repositório é aberto pelo próprio item |
| `workflows` | Opcional. Os workflows que o endereço pode citar com `?workflow=`. Sem um nome, vale a execução mais nova de qualquer workflow com testes de navegador |
| `branches` | Opcional. As branches que o endereço pode citar com `?branch=`. Sem um nome, vale a branch padrão |

```yaml
badges:
  - { repo: acme/shop, workflows: [e2e], branches: [release] }
```

- Um repositório privado nessa lista mostra o resultado dele a todos que alcançam o servidor, que é para isso que um selo serve. Ele diz `passed`, `unknown` ou quantos testes falharam, e nada mais: nenhum nome, erro, commit ou data.
- Um nome que não está em `workflows` ou `branches` responde `unknown`, exista ele ou não, para que ninguém descubra os nomes de um repositório privado por tentativa.
- Até 200 repositórios, cada um com até 20 workflows e 20 branches.
- A página dos testes de navegador de um repositório listado dá o Markdown para colar. O que ele diz em cada caso, e como usá-lo, está em [Resultados dos testes](guide/27-end-to-end-tests.md#a-badge-for-a-readme); o que ele não pode fazer está em [Segurança](guide/12-security-and-verification.md#the-badge).
- Como `exports`, `badges` é recusado em um arquivo encontrado pelo nome na pasta em que o comando roda; passe o arquivo com `--config`.

## delivery (entregas)

`delivery` diz o que conta como um deploy de um repositório, para a página [Entregas](guide/29-delivery.md). Sem um item, decidem os deployments do repositório no GitHub, quando há algum, e a página pede que uma pessoa escolha quando não há nenhum.

```yaml
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
  acme/docs: "branch:main"
```

| Valor | Um deploy é |
| --- | --- |
| `environment:NAME` | Um deployment do GitHub para aquele environment que terminou |
| `workflow:NAME` | Uma execução daquele workflow que deu certo ou falhou, menos as de pull requests |
| `branch:NAME` | Um push para aquela branch: as execuções dele juntas, com falha quando uma delas falhou |

No máximo 500 repositórios, cada um como `owner/name`. Uma pessoa pode escolher outra definição na página, para si mesma e no endereço que compartilha.

## github actions (ações no GitHub)

`github.actions.write` (no início `false`) liga as ações do painel que escrevem no GitHub: rodar uma execução de novo, rodar de novo só os jobs que falharam, cancelá-la, iniciar um workflow, aprovar um pull request e fazer o merge dele. Enquanto está em false, os botões ficam escondidos e as rotas respondem 404. O arquivo local tem essa chave em `github`; o servidor do time lê `github.actions.write` na configuração JSON dele. Uma mudança precisa de um reinício.

`github.actions.approve` (no início `false`, precisa de `write`) liga à parte a aprovação de um pull request, porque uma aprovação conta para a proteção de uma branch. Enquanto está em false, a rota de aprovar responde 404 `approve_off` e o botão fica escondido. Aprovar recusa com 403 `self_approval` quando quem age é quem abriu o pull request, e um merge por essa pessoa precisa da aprovação de outra (nunca a de um bot).

```yaml
github: { actions: { write: true, approve: false } }
```

Em um servidor do time, as ações precisam de um GitHub App configurado e rodam com o token do GitHub da própria pessoa conectada: o GitHub só permite o que o App e a pessoa podem, os dois, e atribui a ação à pessoa. Quem não tem `push` no repositório recebe 404, e um merge também precisa de `maintain` ou `admin`; um campo de permissão que falta vale como nenhuma permissão. Uma sessão sem o token da pessoa é recusada. Na sua máquina, a ação usa o token local, e as rotas que escrevem precisam então do link de acesso de uso único que o `serve` abre, a mesma proteção por cookie de um `serve` que escuta fora da própria máquina.

Antes de enviar um merge, o servidor lê o pull request: ele tem de estar aberto, não ser um rascunho, continuar no commit que a pessoa viu e ter o estado `clean`, `has_hooks` ou `unstable`. `blocked`, `dirty`, `behind` e `unknown` são recusados, cada um com o próprio erro, e não há como passar por cima. As rotas permitem 10 ações por minuto por pessoa e repositório (até 3 de uma vez, depois 429 `rate_limited`, na auditoria como `.denied reason=rate`) e recusam a mesma ação enviada duas vezes ao mesmo tempo (409 `in_flight`). O `ref` de um workflow iniciado é o nome simples de uma branch ou de uma tag, `refs/heads/...` ou `refs/tags/...`; são recusados os refs de pull requests, `..`, um `-` no começo, uma `/` no fim, `@{` e `.lock`. As ações também se recusam a rodar sem um lugar para guardar a auditoria (503 `audit_off`).

A credencial precisa das permissões correspondentes: `actions: write` para rodar de novo, cancelar e iniciar, `pull_requests: write` e `contents: write` para aprovar e fazer merge (em um token local, os escopos `repo` e `workflow`, ou um token fine-grained com essas duas permissões). Em um servidor do time a pessoa também precisa de `act_github` (os papéis `maintainer` e `admin`, veja [AUTHZ.md](AUTHZ.md)). Cada tentativa entra na auditoria, a proteção da branch e as revisões obrigatórias nunca são puladas, e o merge sempre envia o commit que a pessoa viu. As requisições dessas ações contam para o limite do GitHub e nunca são seguradas pela parte descrita abaixo.

## github budget (parte do limite do GitHub)

`github.budget_percent` (de 1 a 100, no início 20; a opção `--github-budget` vale mais) é a parte do limite de requisições por hora do GitHub que o próprio Mitoshi pode gastar com consultas em segundo plano. Só contam as requisições cobradas do próprio Mitoshi na hora atual do limite (um 304 é de graça); o que outras ferramentas gastaram do mesmo token não conta. Depois da metade da parte dele, o Mitoshi estica cada intervalo entre consultas, até 20 vezes conforme o gasto se aproxima dela, e quando a atinge ele pausa as consultas em segundo plano até o limite recomeçar (`X-RateLimit-Reset`). Com um GitHub que não define um limite, como um Enterprise Server até que o administrador dele defina um, não há essa parte, e a chave não tem efeito. Com as consultas em pausa, `GET /api/sync` marca cada repositório com `stale: "budget"` e `paused_until`, e o painel diz que a atualização em segundo plano está em pausa e quando ela volta. As requisições causadas por uma pessoa que abre uma página (uma execução, os jobs dela, os pull requests, os logs) são sempre enviadas.

A única parada de verdade é o limite do próprio GitHub: quando `X-RateLimit-Remaining` está quase em zero ou o GitHub responde 403 ou 429, o Mitoshi não envia nada até o limite recomeçar, `GET /api/sync` marca os repositórios com `stale: "rate_limit"`, os endereços de leitura respondem 429 com `paused_until`, e o painel mostra os dados guardados com "GitHub rate limit reached, resumes at HH:MM". O servidor do time lê a mesma chave em `github`, na configuração dele. `GET /metrics` mostra `mitoshi_github_budget_allowance`, `mitoshi_github_budget_spent`, `mitoshi_github_budget_paused` e `mitoshi_github_budget_stretch`.

```yaml
github: { budget_percent: 20 }
```

### Uma execução terminada

Cada execução terminada de um repositório que é lido em segundo plano é avisada uma vez: aos destinos, às exportações e ao armazenamento dos resultados dos testes de navegador. O que está configurado decide quanto dela é lido. As requisições cobradas por uma execução com uma página de jobs:

| Configurado | Requisições |
| --- | --- |
| Nada, ou um destino com `broken_test` ou `flaky_rate` | 3: a lista de execuções, os jobs dela e a lista de artefatos. Mais uma por artefato que combina com `tests.artifact_globs` ou que tem no nome a [interface ou a acessibilidade dela](#tests) |
| Um destino com `failure` | As mesmas 3 para uma execução que não falhou. 10 para uma que falhou, que é lida por inteiro: também o arquivo do workflow, as execuções verdes anteriores, os check runs, a tentativa mais nova e o log e as anotações do job que falhou (2 por job que falhou, no máximo 12 jobs) |
| Um destino com `regression` ou `finding:<severity>` que recebe a execução, ou uma exportação | 7 para uma execução que não falhou, 10 para uma que falhou |

A primeira execução de um workflow em uma branch que é lida por inteiro também lê os jobs de até dez execuções verdes anteriores (`history_runs` de `thresholds.REG001`), que ficam guardados dali em diante. Depois de 20 segundos ela não começa a ler mais nenhuma, o que só acontece em um workflow com centenas de jobs; a análise então diz quantas leu. O `logs.index` de um servidor do time acrescenta os logs que ele guarda.

Essas requisições são trabalho em segundo plano e saem da mesma parte. As execuções são lidas uma por vez, e nada é lido de uma que ninguém abriu enquanto resta menos de um quarto da parte, restam menos de 100 requisições ou o repositório espera depois de um erro. Os resultados de navegador dela são então guardados quando alguém a abre.

Depois de um início, ou quando um repositório volta a ser lido depois de uma longa pausa, o Mitoshi não recupera tudo o que perdeu. Uma execução que terminou antes de o processo iniciar, ou mais de 20 minutos antes de ser vista, está atrasada: as atrasadas são lidas da mais nova para a mais antiga, no máximo 20 por hora no servidor inteiro, e só quando terminaram nas últimas 6 horas. O log diz quando alguma fica de fora.

- Uma execução que terminou mais de 6 horas antes de o servidor voltar não gera nenhum aviso nem exportação, nem agora nem depois. Os resultados de navegador dela são guardados quando alguém a abre.
- Depois de um reinício, os destinos e as exportações não recebem nenhuma execução que terminou antes do início, por mais recente que seja. De uma que terminou com o servidor desligado só são recuperados os resultados de navegador, e com eles `broken_test` e `flaky_rate`.

## extensions (extensões)

Uma extensão é uma pasta com um arquivo `extension.yaml` que acrescenta detectores, leitores de testes, destinos, blocos, preços de runners ou links; o esquema desse arquivo é o [`extension.schema.json`](../extension.schema.json). O `mitoshi serve` e o `mitoshi server` olham um diretório uma vez por segundo. Uma pasta posta ali funciona cerca de dois segundos depois, uma que mudou é trocada por inteiro, e uma que é tirada não deixa nada para trás. Esta seção diz onde fica o diretório e o que uma extensão pode fazer:

```yaml
extensions:
  dir: /etc/mitoshi/extensions
  secrets: /etc/mitoshi/extension-secrets
  programs: true
  pins:
    our-chat: "sha256:5f0c7f1b3a0e2a7d7f1a3f6f1e0d9c8b7a69584736251403f2e1d0c9b8a79685"
  pinned_only: false
```

| Chave | Significado |
| --- | --- |
| `enabled` | `false` não carrega nenhuma extensão |
| `dir` | O diretório. Sem ele: `extensions` ao lado da configuração do usuário (`$XDG_CONFIG_HOME/mitoshi/extensions`) no `serve`, e `extensions` ao lado do arquivo que `actions_config` indica no `server` |
| `secrets` | O diretório dos arquivos que uma extensão pode indicar para um endereço ou um cabeçalho. No início: `extension-secrets`, ao lado de `dir` |
| `programs` | Se uma extensão pode trazer programas próprios. No início: `true` no `serve`, em que quem pôs a pasta ali é quem roda o servidor, e `false` no `server` |
| `pins` | O SHA-256 que a extensão de um nome tem de ter, como Settings, Extensions mostra. Outro conteúdo é recusado |
| `pinned_only` | `true` recusa toda extensão que `pins` não tem |

- O diretório nunca é o de um repositório. Um `mitoshi.yaml` encontrado pelo nome na pasta em que o comando roda e que tem esta seção é recusado, como um que tem `detectors`; passe-o com `--config`.
- O hash cobre os nomes, os tamanhos e o conteúdo de todos os arquivos da pasta, e se cada um pode ser executado. Arquivos e pastas cujos nomes começam com um ponto não fazem parte de uma extensão. Um link que sai da pasta é recusado.
- Uma extensão com um erro não é aplicada. A última versão certa dela continua valendo, e o log e Settings, Extensions dizem o arquivo, a linha e o que está errado. Nenhuma outra extensão é afetada.
- Uma que foi desligada em Settings continua desligada, também quando a pasta dela é trocada ou volta, até ser ligada ali. A escolha fica em `extensions.json`, na pasta de estado do `serve`, e nas configurações de um servidor do time (`platform.settings: database`; sem um banco, ela dura enquanto o processo durar).
- Uma extensão só lê as variáveis cujos nomes começam com `MITOSHI_EXT_`, e só para o que o manifesto dela indica. Os programas dela recebem um ambiente vazio, como os de [`detectors`](#detectors-external).
- Em um servidor do time, cada carga, mudança, remoção e recusa é uma linha do registro de auditoria com o hash: `extension.load`, `extension.change`, `extension.remove`, `extension.broken`, `extension.refuse` e `extension.off`, por `system`, e `extension.switch` e `extension.reload`, pela pessoa.

| Limite | Valor |
| --- | --- |
| Extensões no diretório | 64 |
| Arquivos de uma extensão | 256, no máximo 4 pastas de profundidade, 64 MiB ao todo |
| Itens que uma extensão acrescenta, de cada tipo | 50 |
| Um programa detector | 5 s e 1 MiB de saída por execução |
| Um leitor de testes | 16 MiB por relatório e 20.000 resultados dele; um programa tem 10 s e 4 MiB de saída |
| O corpo de uma mensagem | 64 KiB para o modelo, 256 KiB para o que ele escreve |
| Programas ao mesmo tempo, de todas as extensões e dos detectores externos | 4 |

Só o `serve`, o `watch` e o `server` carregam extensões; o `analyze`, o `tui`, o `mcp` e a GitHub Action, não.

## repos e polling (quais repositórios e com que frequência)

`polling.sync` (`on-demand`, no início, ou `background`; a opção `--sync` vale mais) decide se um `serve` ou `watch` local consulta o GitHub de tempos em tempos. Com `on-demand`, o GitHub é lido para as páginas que alguém abre e para nada mais: uma página que já foi lida é respondida na hora com o que está guardado e conferida em seguida, uma que nunca foi lida espera pelo GitHub, e uma atualização, pelo botão ou pelo intervalo automático da interface (no início desligado), sempre pergunta. `fast_s`, `slow_s`, `reconcile_s` e `idle_max_s` só valem com `background`. Atualizar um repositório até 5 segundos depois da última leitura responde com o que está guardado. `GET /api/config` mostra o modo em `sync` em um servidor local (ele não aparece no servidor do time, que usa webhooks e consultas de conferência).

`repos` lista os repositórios que um `serve` local segue (no máximo 200, `owner/name`), junto com os de `--repo`. `polling` define `fast_s` (execuções em andamento) e `slow_s` (repositórios parados), cada um de 1 a 3600, com `fast_s` não acima de `slow_s`; as opções `--fast` e `--slow` valem mais. `reconcile_s` (no início 600) é o único intervalo de consulta de um repositório cujo webhook funciona, e `idle_max_s` (no início 300) é até onde cresce o intervalo de um repositório consultado em que nada acontece; `hook_window_s` (no início 900) é por quanto tempo, depois da última entrega conferida, um repositório vive só dos webhooks antes de as consultas voltarem. Os três vão de 1 a 3600, e `reconcile_s` e `idle_max_s` não ficam abaixo de `fast_s`. Veja [o caminho dos dados](../CONTRACT.md#data-path).

## Quais organizações aparecem

Quais donos o Mitoshi mostra não é uma chave deste arquivo. Vale, nesta ordem: `discover.orgs` da configuração do servidor do time ou `serve --org` (pode ser repetido), que fixa a escolha e deixa Settings, Organizations só para leitura, com esse motivo; senão, a escolha salva naquela página (`GET` e `PUT /api/settings/orgs`, a chave global `org_scope` das configurações); senão, todos os donos que o token vê. O `serve` guarda a escolha em `org-scope.json`, na pasta de estado dele; um servidor do time a guarda no banco de configurações com `platform.settings: database`, ou na memória sem ele.

## A página Settings e `/api/settings`

A página Settings edita `repos`, `polling`, `thresholds` e `disable` do arquivo em uso, a página Alerting edita `rules` e `sinks`, e as duas aplicam tudo ao servidor no ar. Sem um arquivo, o `serve` cria `$XDG_CONFIG_HOME/mitoshi/mitoshi.yaml` (modo 0600) na primeira vez que você salva. As chaves que a página não edita, os comentários e a ordem são mantidos, e o arquivo é escrito de uma vez só e conferido de novo.

- `GET /api/settings`: `{mode, writable, read_only_reason, file, file_exists, general{repos, can_follow, polling{fast_s,slow_s,max_s}, history_runs{value,default,min,max}}, detectors[{id,name,enabled,thresholds[{key,default,min,max,min_open,integer,value,custom}]}], data{store{kind,path}, retention|null, caches[{name,entries,ttl_s}]}, tokens{github{source,configured,scopes,scopes_known,reads[{right,worked}],rate_remaining,rate_limit,rate_reset_at,no_limit,error}, ingest{configured,path,can_rotate}}, config{file,digest,loaded_at,changed,restart[{key,why}],flags[{key,flag}],errors[{line,message}],failed_at}}`. Os valores dos tokens nunca são devolvidos. `scopes_known` é falso para um token cujos direitos o GitHub não informa, como um token fine-grained; `reads` diz então, para cada direito, se a última leitura que precisa dele funcionou. `config` é a última leitura do arquivo: `digest` é o hash do que está valendo, `changed`, as chaves que essa leitura trouxe, `restart`, as que esperam por um reinício, `flags`, as que uma opção substitui, e `errors`, com `failed_at`, por que um arquivo mais novo não está valendo.
- `PATCH /api/settings` (JSON): `{general:{repos:{add,remove}, polling:{fast_s,slow_s}, history_runs}, detectors:{ID:{enabled, thresholds:{key:number|null}}}, rules:{ID:rule|null}, sinks:{name:sink|null}}`; `null` devolve um limite ao valor do início e remove uma regra ou um destino ([a forma dos dois](../CONTRACT.md#alerting)). Só o que mudou é escrito, e os comentários em volta das outras regras e dos outros destinos ficam. Um repositório novo é conferido antes com o acesso ao GitHub. Os erros são `422` em problem+json com `errors[{field,message}]`; `409` quando o arquivo é só para leitura ou quem manda é ele, ou quando ele tem um erro que precisa ser consertado antes. Salvar lê o arquivo antes de escrever, então uma mudança feita em um editor há um instante é mantida.
- `POST /api/settings/ingest-token/rotate`, `POST /api/settings/cache/clear`: o tipo de conteúdo tem de ser JSON.
- `POST /api/settings/sinks/{name}/test`, `GET /api/alerting/recent`: uma mensagem de teste, e o que os destinos enviaram há pouco.
- `GET` e `POST /api/alerting/effect`: o que cada detector diz sobre as últimas 30 execuções, e o que uma regra ou um limite diria antes de você salvar.
- `GET /api/extensions`, `PATCH /api/extensions/{name}` e `POST /api/extensions/reload`: as [extensões](#extensions) deste servidor, o botão de ligar de uma, e uma leitura da pasta na hora. Veja [CONTRACT.md](../CONTRACT.md#extensions).
- No `server` do time: precisa da ação `admin_settings` (o papel `admin`), cada mudança entra na auditoria, editar os repositórios é recusado, e editar os detectores precisa de um arquivo em `actions_config`.
- `GET /api/integrations`: o estado do MCP, os clientes conectados, os trechos de configuração, o estado do GitHub App e do webhook, os destinos. `POST /api/mcp/report` recebe os relatos de sessão do `mitoshi mcp` com o token de envio (`--no-report` ou um servidor que não responde os desliga).

## ai (só na configuração do servidor)

O assistente começa desligado em dois níveis. O bloco `ai` da configuração do servidor (nunca do `mitoshi.yaml`, que recusa a chave) é de quem opera: ele define os provedores e o teto; cada organização (o dono dos repositórios) liga o seu abaixo dele por `GET` e `PUT /api/admin/ai`. Campos desconhecidos são recusados, e as chaves dos provedores são nomes de variáveis de ambiente, nunca os valores.

```json
"ai": {
  "enabled": true,
  "providers": [
    {"id": "anthropic", "kind": "anthropic", "locality": "external", "api_key_env": "ANTHROPIC_API_KEY", "models": ["claude-opus-5-5", "claude-haiku-5-5"]},
    {"id": "vllm", "kind": "openai_compat", "locality": "private", "base_url": "http://vllm.ai.svc:8000/v1", "models": ["llama"]}
  ],
  "default": {"provider": "anthropic", "model": "claude-opus-5-5", "fast_model": "claude-haiku-5-5", "effort": "medium"},
  "limits": {"max_tool_calls": 8, "turn_seconds": 120, "max_turn_tokens": 16000, "requests_per_minute": 20, "active_turns": 2},
  "budgets": {"user_day_micro_usd": 5000000, "tenant_day_micro_usd": 50000000},
  "prices": {"claude-opus-5-5": {"input_micro_usd": 5000000, "output_micro_usd": 25000000, "cache_read_micro_usd": 500000}},
  "egress": {"allowed_hosts": ["api.anthropic.com"]}
}
```

| Chave | Significado |
| --- | --- |
| `ai.enabled` | Liga o assistente. Com `false`, os provedores ainda são conferidos, mas nunca criados, e as chaves de limites abaixo não são obrigatórias |
| `ai.providers[].id` | O nome em minúsculas que `ai.default.provider` e a escolha da organização usam |
| `ai.providers[].kind` | `anthropic` ou `openai_compat`. Um tipo desconhecido impede o início e lista os conhecidos; `fake` existe para os testes e é recusado |
| `ai.providers[].locality` | `external` (os pedidos saem da sua rede: precisa de `api_key_env`, de um preço para cada modelo, de https e de um servidor de `base_url` listado em `ai.egress.allowed_hosts`) ou `private` (dentro do cluster, http permitido, todos os tipos de dados podem ser enviados) |
| `ai.providers[].base_url` | `openai_compat`: a raiz da API com `/v1` (`/chat/completions` e `/embeddings` são acrescentados). `anthropic`: opcional, no início `https://api.anthropic.com`. Só quem opera a define: uma organização nunca escolhe um endereço |
| `ai.providers[].api_key_env` | O nome da variável de ambiente que tem a chave. Obrigatório para `external`, opcional nos outros. A chave é lida uma vez, nunca entra em um log e é escondida nos erros do provedor |
| `ai.providers[].models` | Os ids dos modelos que podem ser pedidos ao provedor. Os da Anthropic são exatos: `claude-opus-5-5`, `claude-sonnet-5-5`, `claude-haiku-5-5` |
| `ai.providers[].fallbacks` | Só `anthropic`: `default` pede à API que tente em outro modelo um pedido recusado (a beta `server-side-fallback-2026-07-01`) |
| `ai.providers[].api_version` | Só `anthropic`: o cabeçalho `anthropic-version`, no início `2026-10-21` |
| `ai.providers[].dimensions` | `openai_compat`: o tamanho do vetor, quando se sabe que o provedor devolve um fixo; senão, ele é aprendido na primeira chamada |
| `ai.default.provider`, `model`, `fast_model` | O provedor e os modelos de uma resposta; `fast_model` serve para títulos e classificações baratas. Os dois têm de estar em `models` do provedor |
| `ai.default.effort` | `low`, `medium` (no início), `high`, `xhigh` ou `max`. Vai em cada pedido à Anthropic como `output_config.effort` |
| `ai.limits` | Os limites por resposta e por pessoa, que uma organização nunca pode aumentar; os do início estão acima |
| `ai.budgets` | `user_day_micro_usd` e `tenant_day_micro_usd`, obrigatórios e maiores que zero enquanto `enabled` é true; uma organização só pode baixá-los |
| `ai.prices` | Milionésimos de dólar por milhão de tokens, por modelo (`input`, `output`, `cache_read`) |
| `ai.egress.allowed_hosts` | Os servidores que este pode alcançar para o assistente |
| `ai.retrieval.embeddings.enabled` | Acrescenta a busca por vetores a `search_logs`, ao lado da busca por texto. Desligada no início; precisa de `ai.enabled`, de um `postgres://` com a extensão `pgvector` (veja [Instalar em um servidor](DEPLOY.md#pgvector-for-embeddings)) e de `platform.queue.enabled` |
| `ai.retrieval.embeddings.provider` | O id de um item de `ai.providers` do tipo `openai_compat` (o único que cria vetores; a Anthropic não tem um endereço para isso). Um provedor `external` também fica preso a `ai.egress` e ao tipo de dados `log_excerpts` da organização |
| `ai.retrieval.embeddings.model` | Um modelo listado em `models` daquele provedor |
| `ai.retrieval.embeddings.dimensions` | O tamanho do vetor que o modelo devolve, de 1 a 2000; tem de ser igual ao `dimensions` do provedor, quando ele está definido. Um vetor de outro tamanho é recusado, nunca guardado |

### A busca nos logs

No assistente, `search_logs` ordena as linhas do índice dos logs dos jobs (`log_chunks`, veja [Arquivos grandes e logs dos jobs](#blob-store-and-job-logs)) com `websearch_to_tsquery` e `ts_rank_cd`. O dono é o da conversa, e só entram os repositórios que quem pergunta pode ler com `read_runs` e `export`: as duas condições estão no SQL, aplicadas antes da ordenação e do `LIMIT`. Uma busca com a forma `field:value` ou `-term`, ou sem texto, ainda passa pela busca estruturada de `GET /api/logs`. Com os vetores ligados, a lista por vetores (distância de cosseno em `chunk_embeddings`, HNSW com varredura em etapas) é juntada com a lista por palavras pela posição em cada uma (`k = 60`); se criar o vetor da busca falha, a resposta é a lista por palavras, e `coverage.source` diz `retrieval:lexical_fallback` (`retrieval:lexical` ou `retrieval:hybrid` nos outros casos). Voltam no máximo 100 linhas.

```json
"ai": {
  "retrieval": {"embeddings": {"enabled": true, "provider": "vllm", "model": "bge-m3", "dimensions": 1024}}
}
```

Criar os vetores é um trabalho em segundo plano por dono (`retrieval.embed`), que começa quando o log de um job é guardado e uma vez no início (`retrieval.fanout`), para que uma mudança em `model` ou `dimensions` refaça todas as linhas. Um dono só entra quando a escolha `ai` dele está ligada e, com um provedor `external`, tem `log_excerpts` marcado. O texto enviado passa antes pela remoção de segredos. As linhas levam o modelo e o tamanho, e uma busca só lê o par configurado, então os modelos nunca se misturam; as linhas de um par antigo são apagadas quando o novo está completo.

Os pedidos à Anthropic nunca levam `thinking`, `budget_tokens`, `temperature` nem um `tool_choice` forçado; as ferramentas usam esquemas com `strict` e `eager_input_streaming`, e cada entrada de uma ferramenta é conferida com o esquema dela antes de virar uma chamada.

- A escolha da organização: `enabled`, `provider`, `model` (da lista permitida), `classes` (`run_metadata`, `findings`, `diagnostics`, `log_excerpts`, `samples`; um provedor externo só vê os marcados), `budgets` (só mais baixos que os de quem opera; `0` usa os dele), `retention_days` (no início 30, no máximo 365) e `audit_content` (`digest`, no início, ou `full`).
- `PUT` recebe `{"version": n, "setting": {...}}`: uma versão velha é `409`, uma escolha inválida, `422` com `errors[{field,message}]`, e uma escrita cuja linha de auditoria não pode ser escrita responde `500` e não muda nada.
- As escolhas ficam na memória do processo até o banco de configurações com versões da plataforma assumir o lugar.

## dashboard e features (o quadro e as partes do painel)

`GET /api/config` devolve `features` (`prs`, `logs`, `diagnosis`, `graph`, `cards`; todas em true, se o arquivo não desligar uma) e `dashboard.panels`.

`features.cards` é o [cartão de um link](guide/03-the-portal.md#the-card-of-a-link): as palavras e a imagem que um chat mostra de um link para este servidor. Com `false`, as páginas ficam como são também para robôs, e todo endereço em `/card/` é um `404`. Uma mudança não precisa de reinício.

### dashboard.panels

O quadro da aba Dashboard da Home para todos os que não têm um próprio. **Monte-o no navegador**: arrume um quadro na Home, abra a lista atrás do nome dele na aba e escolha **Copy as configuration**.

```yaml
dashboard:
  panels:
    - { id: failure-rate, type: failure-rate, span: 6 }
    - { id: cost, type: cost, span: 6 }
    - { id: attention, type: attention, span: 8 }
    - span: 4
      stack:
        - { id: slowest, type: slowest, height: 60 }
        - { id: open-prs, type: open-prs, repo: acme/app, height: 40 }
```

| Chave | Significado |
| --- | --- |
| `id` | O nome do lugar: letras minúsculas, algarismos, `-` e `_`, no máximo 40, e único |
| `type` | O que fica ali: um bloco da tabela abaixo, ou `extension:panel` para um que uma [extensão](guide/31-extensions.md) acrescenta |
| `repo` | `owner/name`, para prender o bloco a um repositório. Quem não pode ver esse repositório recebe o bloco sem o nome dele e sem dados |
| `span` | A largura em doze avos da linha, de 1 a 12, no início 12 |
| `height` | O que a linha do bloco toma do quadro, ou da pilha em que está, em porcentagem, de 1 a 100. Vale o maior valor de cada linha. Uma linha de números sem ele tem a altura de que os números precisam, e as outras linhas sem ele dividem o que sobra |
| `stack` | Linhas de blocos no lugar de um bloco. Tem `span` e `height`, e não tem `id`, `type` nem `repo` |

Os blocos preenchem linhas de 12 colunas, da esquerda para a direita, e uma linha que não está cheia é esticada até a borda. As linhas preenchem a janela, qualquer que seja a altura dela, então a página nunca rola. No máximo 50 blocos, dos quais o quadro mostra os 24 primeiros, e no máximo 6 linhas e pilhas uma dentro da outra.

O painel está em inglês; entre parênteses, o título que cada bloco tem nele.

| Grupo | `type` |
| --- | --- |
| Resultados | `failure-rate` (Failure rate), `run-count` (Workflow runs), `branch-health` (Default branch success), `time-to-green` (Time to green), `failed-today` (Failed, 24 h), `success-week` (Success rate, 7 d), `trends-runs` (Finished runs), `trends-success` (Success rate), `runs-trend` (Runs by result), `failure-trend` (Failure rate over time), `trends-results` (Finished runs by result), `trends-success-rate` (Success rate over time), `attention` (Needs attention), `by-workflow` (Runs by workflow), `recent-runs` (Recent runs) |
| Falhas | `failures-count` (Failed runs), `failures-red` (Red now), `failures-flaky` (Flaky failures), `failures-over-time` (Failed runs over time), `failures-most` (What fails most), `failures-causes` (Causes of failures) |
| Velocidade | `duration` (Usual duration), `trends-p50` (Usual duration, compared), `trends-p95` (Slowest 5%), `duration-trend` (Run duration), `trends-duration` (Duration over time), `duration-spread` (Run duration distribution), `slow-repos` (Slow and fragile), `slowest` (Slowest workflows), `trends-changes` (Slower or faster since), `trends-compared` (Against the period before) |
| Espera | `wait` (Usual waiting time), `in-flight` (In flight now), `wait-trend` (Waiting time), `busy-hours` (When runs start), `queue-hours` (When jobs wait), `queue-load` (Running and waiting), `queue-labels` (Wait by runner), `queue-repos` (Wait by repository) |
| Custo | `cost` (Estimated cost), `cost-month` (Cost this month), `cost-total` (Cost in the range), `cost-per-pull` (Cost per pull request), `cost-lost` (Money lost), `cost-days` (Cost by day), `cost-forecast` (Cost forecast), `cost-budgets` (Budgets), `cost-repositories` (Cost by repository), `cost-workflows` (Cost by workflow), `cost-runners` (Cost by runner), `cost-why-lost` (Where money is lost), `cost-jobs` (Costliest jobs) |
| Entrega | `delivery-frequency` (Deploys), `delivery-lead` (Lead time for changes), `delivery-failure` (Change failure rate), `delivery-restore` (Time to restore), `delivery-deploys` (Deploys by day), `delivery-lead-time` (Lead time over time), `delivery-repositories` (Delivery by repository), `delivery-list` (Deploys, changes and failures) |
| Testes | `results-runs` (Test runs by result), `results-tests` (Tests by result), `results-time` (Duration of a test run), `results-rates` (Failing and flaky test runs), `results-size` (Tests in a run), `interface-trend` (Interface over time), `flaky` (Flaky tests), `flaky-quarantined` (Quarantined tests), `profile-slowest` (Slowest tests, 30 runs), `profile-variable` (Most variable tests), `profile-regressions` (Tests that got slower), `profile-failing` (Failing tests, 30 runs), `profile-packages` (Test time by package), `results-failing` (Failing tests), `results-flaky` (Flaky tests by run), `results-slowest` (Slowest tests), `results-suites` (Suites that fail most), `results-errors` (Most common errors), `interface-newest` (Interface in the newest runs), `interface-views` (Least covered views), `interface-rules` (Recurring accessibility problems) |
| Insights | `insights-time` (Time to win back), `insights-money` (Money to win back), `insights-count` (Insights), `insights-repos` (Repositories with insights), `insights-by-detector` (Savings by detector), `insights-by-repository` (Savings by repository), `tuning-time` (Where the time goes), `insights` (Insights by impact), `tuning-next` (What to change next), `tuning-waste` (Machine time that bought nothing), `tuning-runners` (The runner of each job), `tuning-usage` (Cache storage by repository) |
| Repositórios | `pr-count` (Pull requests open now), `repo-health` (Health by repository), `repos` (Repositories), `open-prs` (Open pull requests) |

Os nomes da primeira versão continuam valendo: `runs` é `recent-runs`, `trend` é `duration-trend`, `prs` é `open-prs`, `findings` é `insights`, `stat` é `success-week`, e `repos` é ele mesmo.

Em um servidor com contas, `GET /api/config` também diz `shared_dashboards: true`: quem tem a ação [`share_dashboards`](AUTHZ.md) compartilha quadros com todos pelo painel. Eles ficam no banco de dados, não neste arquivo, ao lado do quadro de `dashboard.panels`.

## As chaves da plataforma do servidor

`platform.postgres`, `platform.blobs` e `platform.logs` são da configuração do servidor do time (`mitoshi server --config`, em JSON, ou em YAML com as mesmas regras deste arquivo quando o nome termina em `.yaml` ou `.yml`). Um `mitoshi.yaml` encontrado pelo nome em um repositório nunca as leva: ali a chave é recusada como desconhecida. Um JSON Schema para o arquivo do servidor está em [deploy/config/server.schema.json](../../deploy/config/server.schema.json), ao lado de `server.example.json`.

```yaml
store: "postgres://mitoshi_owner@pg:5432/mitoshi?sslmode=verify-full&mitoshi_role=mitoshi_app"
platform:
  postgres:
    direct_dsn: ""        # endereço em modo de sessão para LISTEN, travas e migrate; vazio usa `store`
    migrate: auto         # auto | verify | off
    pool: { max_conns: 20, min_conns: 2, max_conn_lifetime_s: 1800 }
    partitions: { ahead_days: 7 }
  queue:                  # fila de trabalhos; no início desligada
    enabled: false
    workers: 4            # trabalhos ao mesmo tempo por pod, de 0 a 256
    lease_s: 60           # um trabalhador que para de dar sinal perde o trabalho depois disso, de 5 a 3600
    poll_s: 5             # intervalo da consulta reserva e da limpeza de prazos, de 1 a 300
    max_attempts: 5       # tentativas antes de o trabalho ir para a lista dos que falharam, de 1 a 50
  leader:                 # escolha de um líder por trava; no início desligada
    enabled: false
    retry_s: 5            # pausa entre as tentativas de assumir uma função, de 1 a 300
  bus:                    # avisos por LISTEN/NOTIFY; no início desligados
    enabled: false
```

| Chave | Significado |
| --- | --- |
| `migrate` | `auto` (no início) aplica no início as migrações que faltam. `verify` não aplica nada e impede o início, então o pod nunca fica pronto, até todas as migrações que o programa traz estarem aplicadas. `off` não aplica nem confere |
| `direct_dsn` | Um endereço `postgres://` sem senha (use `PGPASSWORD`). `mitoshi migrate` e a conexão de sessão própria o usam; as outras conexões usam `store` |
| `pool` | `max_conns`, `min_conns`, `max_conn_lifetime_s`; zero mantém o valor do driver |
| `partitions.ahead_days` | As partições diárias de `samples` criadas com antecedência, de 0 a 366; zero escolhe 7 |
| `queue` | A fila de trabalhos que sobrevive a um reinício (`internal/platform/queue`). Com um `postgres://`, é a tabela `jobs`, lida com `FOR UPDATE SKIP LOCKED`, com prazos, esperas crescentes e uma lista dos que falharam de vez; com `memory` ou `file:`, é um grupo de goroutines no processo, e os trabalhos não sobrevivem a um reinício. Ela leva a guarda dos logs, o fechamento das medições, a limpeza dos arquivos grandes e os vetores; sem nada disso ligado, os trabalhadores ficam parados |
| `leader` | A escolha de um líder (`internal/platform/leader`), com uma trava de sessão por função. Há duas funções em uso: `poller` lê as execuções do GitHub, e `audit-stream` envia o registro de auditoria. Sem o Postgres, o processo lidera todas. Com `platform.mode: ha`, a função `poller` deixa as consultas ao GitHub em um pod só (veja [CONTRACT.md](../CONTRACT.md#shared-runs-platformmode-ha)); `ha` liga a escolha sem `leader.enabled` |
| `bus` | Os avisos entre réplicas por `LISTEN/NOTIFY` (`internal/platform/bus`), que só levam ids, como um toque para acordar. `platform.mode: ha` precisa deles. Com o Postgres eles também acordam os trabalhadores parados de cada pod quando um trabalho entra na fila; sem ele, ficam dentro do processo |

### Modo e configurações

```yaml
platform:
  mode: ha                         # single (no início) | ha
  settings: database               # file (no início, em single) | database (incluído em ha)
  session_key_previous_env: MITOSHI_SESSION_KEY_PREVIOUS
```

| Chave | Significado |
| --- | --- |
| `mode` | `single` guarda na memória as sessões, as ligações, as sessões MCP, os logins por dispositivo e a lista de webhooks já vistos. `ha` guarda tudo isso no Postgres, para as réplicas dividirem e um reinício manter. `ha` precisa de um `postgres://` e de `platform.bus.enabled: true`, já inclui `settings: database` e recusa no início `auth.bindings_file` e `settings: file` |
| `settings` | `database` guarda os vínculos e as seções `detectors`, `polling` e `dashboard` em `settings_versions`, com checagem de versão, histórico e auditoria; as seções que o arquivo já define ficam só para leitura. Veja [GOVERNANCE.md](GOVERNANCE.md#versioned-settings) |
| `session_key_previous_env` | O nome, opcional, de uma variável de ambiente com a chave de sessão anterior (pelo menos 32 bytes); os cookies assinados e os tokens fechados com ela ainda funcionam enquanto a chave é trocada. Com `session_key_file`, a chave antiga é uma segunda linha do arquivo |

As chaves são conferidas com rigor: uma chave desconhecida, um `direct_dsn` com senha ou qualquer chave de `platform.postgres` com um `store` que não é Postgres impede o início. `queue`, `leader` e `bus` funcionam com qualquer armazenamento, e os três ficam desligados sem `enabled: true`.

### Arquivos grandes e logs dos jobs

`platform.blobs` escolhe onde ficam os objetos grandes (os logs guardados dos jobs). No início é `kind: none`, que deixa o servidor exatamente como antes: nenhum objeto é escrito e nenhum log é guardado. Um armazenamento de arquivos grandes precisa de um `postgres://`, porque cada objeto é acompanhado por uma linha em `blob_refs` (a limpeza de órfãos e a da retenção a leem).

```yaml
platform:
  blobs:
    kind: s3              # none | file | s3
    file: { dir: /var/lib/mitoshi/blobs }
    s3:
      bucket: mitoshi-prod
      prefix: team        # prefixo opcional dentro do bucket
      region: eu-west-1
      endpoint: ""        # serviço compatível com S3; vazio usa a AWS
      path_style: false   # true para o MinIO e a maioria dos emuladores
      credentials: chain  # chain | static
      access_key_id_env: ""        # só com static: nomes de variáveis de ambiente
      secret_access_key_env: ""    # só com static
      sse: kms            # none | s3 | kms
      kms_key_id: ""      # vazio com sse: kms usa a chave padrão do bucket
      presign_ttl_s: 120  # de 0 a 300
      proxy_max_bytes: 8388608
  logs:
    index: failed         # off | failed | all
```

| Chave | Significado |
| --- | --- |
| `blobs.kind` | `none` (no início), `file` (uma pasta, para uma máquina só) ou `s3` |
| `blobs.file.dir` | Obrigatório para `file`. A pasta é criada com `0700`; os objetos têm `0600` e são escritos em um arquivo temporário e renomeados |
| `s3.bucket`, `prefix`, `region` | O bucket, um prefixo opcional e a região. O bucket é obrigatório |
| `s3.endpoint`, `path_style` | O endereço de um serviço compatível com S3 (MinIO, Ceph) e o bucket no caminho, e não no nome do servidor |
| `s3.credentials` | `chain` (no início) tenta, nesta ordem, `AWS_ACCESS_KEY_ID` e `AWS_SECRET_ACCESS_KEY` (com `AWS_SESSION_TOKEN`), IRSA (`AWS_WEB_IDENTITY_TOKEN_FILE` com `AWS_ROLE_ARN`, pelo STS) e os metadados da instância (IMDSv2); as credenciais temporárias são renovadas antes de vencer. `static` lê as duas variáveis indicadas em `access_key_id_env` e `secret_access_key_env`; a configuração tem os nomes, nunca os valores |
| `s3.sse` | `kms` envia `aws:kms` (com `kms_key_id`, quando definido), `s3` envia `AES256`, `none` não envia o cabeçalho. Use `kms` junto com a política do bucket em [DEPLOY.md](DEPLOY.md#blob-store) |
| `s3.presign_ttl_s` | Por quantos segundos vale um endereço assinado de download; no início 120, no máximo 300 |
| `s3.proxy_max_bytes` | Os downloads até esse tamanho passam pelo servidor; os maiores podem ir para um endereço assinado. No início 8 MiB |
| `logs.index` | De quais jobs terminados o log é guardado e indexado: `failed` (no início, quando o armazenamento está ligado) guarda o dos jobs que falharam, `all`, o de todos os terminados, `off`, nenhum. Tudo menos `off` precisa de `platform.blobs` e de um `postgres://` |

Impedem o início: uma chave desconhecida, um bloco `file` ou `s3` que não combina com `kind`, um `s3.kms_key_id` sem `sse: kms`, uma credencial fixa sem os dois nomes de variáveis, um nome de variável que não é válido e um `presign_ttl_s` acima de 300.

### Tokens de API

```yaml
tokens:
  default_days: 90    # duração de um token que não pede nenhuma; 0 mantém 90
  max_days: 365       # maior duração que um token pode pedir; 0 mantém 365, no máximo 3650
```

`tokens.default_days` não pode passar de `tokens.max_days`. Os tokens são criados no painel ou pela API, nunca na configuração ([AUTH.md](AUTH.md#api-tokens)).

### Chaves de identidade (só na configuração do servidor)

| Chave | Significado |
| --- | --- |
| `auth.providers` | As formas de login: `id`, `kind`, `tenant` ou `issuer`, `client_id`, `client_secret_env` ou `client_secret_file`, `scopes`, `groups_claim`, `display_name`, `require` (`acr`, `amr`, `max_age_minutes`) e `logout`. Veja [AUTH.md](AUTH.md#providers) e, para os campos de cada provedor, [AUTH-PROVIDERS.md](AUTH-PROVIDERS.md) |
| `auth.bindings`, `auth.bindings_file` | Quem recebe qual papel. Veja [AUTH.md](AUTH.md#bindings) |
| `auth.scim` | `provider`, `token_env` ou `token_file` (pelo menos 32 bytes, um token por linha) e `group_roles`: abre `/scim/v2` para as pessoas de um provedor. Veja [AUTHZ.md](AUTHZ.md#scim-provisioning-optional) |
| `identity.*` | A forma curta para um provedor só: os mesmos campos, com `scim_token_env`, `scim_token_file` e `scim_group_roles` para o SCIM. Não pode ser usada junto com `auth.providers` |
| `audit.streams` | Envia o registro de auditoria a outros sistemas à medida que ele é escrito: `id`, `kind` (`syslog`, `https` ou `otlp`), `address`, `token_env` ou `token_file`, `scheme`, `ca_file`, `cert_file` e `key_file`, `from`. Veja [GOVERNANCE.md](GOVERNANCE.md#audit-stream) |
| `session_key_env` ou `session_key_file` | A chave que assina as sessões, com pelo menos 32 bytes. O arquivo tem uma chave por linha, a primeira assina, e ele é lido de novo quando muda. Veja [AUTH.md](AUTH.md#keys-that-rotate) |

## Estender em Go

`detect.Register(d)` acrescenta um detector ao catálogo, ao lado dos embutidos (devolve um erro quando o id está vazio ou já existe; confira-o no início). `detect.Build` devolve o catálogo mais os detectores extras, menos os desligados; `config.Config.Configure` aplica um arquivo a um `engine.Engine`.
