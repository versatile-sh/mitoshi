# Exportar para Grafana, OTLP e ferramentas de incidentes

<!-- description: Leve as execuções, os custos e os achados para o Prometheus, um coletor OTLP, o Grafana e as ferramentas de incidentes que você já usa. -->

O Mitoshi pode enviar os dados de CI de todos os repositórios que segue para as ferramentas de monitoramento que você já usa. Tudo aqui é opcional e começa desligado, e fica no mesmo arquivo que os destinos de avisos (`mitoshi.yaml`, ou o arquivo indicado por `actions_config` no `server`); cada segredo é lido de uma variável de ambiente de que o arquivo só diz o nome.

| Você quer | Ligue | Vai para |
| --- | --- | --- |
| Gráficos e alertas da frota no Prometheus | `exports.prometheus` | `GET /metrics` |
| Cada execução como um trace, mais as mesmas métricas | `exports.otlp` | qualquer coletor OTLP/HTTP |
| Chamados e incidentes que se fecham sozinhos | uma entrada em `sinks` do tipo `incident_io`, `pagerduty` ou `opsgenie` | a ferramenta de incidentes |
| Um quadro pronto | importe `deploy/grafana/mitoshi-ci-fleet.json` | Grafana 11 ou mais novo |
| Regras de alerta para começar | importe `deploy/grafana/mitoshi-ci-alert-rules.json` | os alertas do Grafana 11 ou mais novo |

O bloco `exports` só é lido pelo `serve` e pelo `server`. O Mitoshi exporta uma execução uma vez, quando ela terminou e os jobs dela foram lidos, tenha alguém aberto a execução ou não, e só se ela terminou depois que o processo iniciou, então um reinício nunca repete o passado: uma execução que terminou com o servidor desligado nunca é exportada, nem uma que terminou mais de 6 horas antes de um servidor que estava dormindo vê-la. Uma exportação lê por inteiro cada execução concluída, por causa dos achados; quanto isso custa está em [CONFIG.md](CONFIG.md#a-completed-run). Enquanto o orçamento do GitHub está baixo, uma execução é exportada sem eles: o span dela não tem `mitoshi.findings.count`. Um `serve` local que lê quando alguém pede exporta só as execuções que alguém abre. As configurações são lidas no início; reinicie para mudá-las.

Um arquivo de configuração encontrado pelo nome na pasta em que o programa roda não pode ligar `exports`, uma ferramenta de incidentes, [`issues`](CONFIG.md#issues) nem [`badges`](CONFIG.md#badges): ele é recusado, com uma mensagem que pede para passá-lo com `--config`, a mesma regra que protege os detectores externos. Um arquivo dado com `--config`, o arquivo da pessoa e o `actions_config` do `server` são confiáveis.

## Configure em 3 passos

1. **Declare.** Acrescente ao arquivo de configuração os blocos de que precisa:

   ```yaml
   exports:
     prometheus: { enabled: true }
     otlp:
       endpoint_env: MITOSHI_OTLP_ENDPOINT
       headers_env: MITOSHI_OTLP_HEADERS

   sinks:
     - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }
   ```

2. **Dê os valores** no ambiente do processo, nunca no arquivo:

   ```sh
   export MITOSHI_OTLP_ENDPOINT=https://otlp-gateway-prod-us-central-0.grafana.net/otlp
   export MITOSHI_OTLP_HEADERS='Authorization=Basic%20<base64 of instance:token>'
   export MITOSHI_PD_ROUTING_KEY=<events v2 integration key>
   ```

   O início falha, com uma mensagem que cita a variável (nunca o valor dela), quando uma está vazia, malformada ou não é `https` (`http` só é aceito na própria máquina).

3. **Veja.** Colete o `/metrics`, importe o quadro (Dashboards, New, Import, envie `deploy/grafana/mitoshi-ci-fleet.json`, escolha a sua fonte Prometheus) e quebre um build para ver o alerta abrir e depois se resolver.

O Mitoshi é a etapa antes do Grafana, e não um substituto: o painel responde "o que acabou de acontecer nesta execução", e a exportação guarda o histórico e os alertas na ferramenta que você já usa. Defina `exports.grafana_url` com o endereço do quadro importado, e o painel mostra um link `Open in Grafana` na página Trends de um repositório. Ele leva `var-org`, `var-repo`, `var-workflow` e `var-ref_class` (as variáveis do quadro) e o intervalo de tempo como `from` e `to`, em milissegundos ([CONFIG.md](CONFIG.md#exports)).

## Prometheus

`exports.prometheus.enabled: true` acrescenta as séries de CI ao `/metrics`. As séries de operação continuam como estão. O `/metrics` mantém a regra de acesso dele: em um servidor do time, um token de API com o escopo `metrics` ou uma sessão de administrador ([coletar o /metrics](DEPLOY.md#scraping-metrics)).

```yaml
scrape_configs:
  - job_name: mitoshi
    authorization: { credentials_file: /etc/prometheus/mitoshi-metrics-token }
    static_configs: [{ targets: ["mitoshi.internal:8080"] }]
```

`ref_class` separa as execuções por onde rodaram: `default` (a branch padrão, mais as execuções de `schedule`), `pr` (execuções de `pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment` e `merge_group`) e `other` (qualquer outra branch ou tag). A branch padrão é a que o GitHub informa para o repositório, lida no início e a cada 10 minutos; até o Mitoshi lê-la, `main`, `master` e `trunk` contam como a padrão. Uma série mantém a classe em que foi contada, então uma branch padrão que muda de nome começa séries novas.

| Série | Tipo | Rótulos |
| --- | --- | --- |
| `mitoshi_ci_runs_total` | counter | `org`, `repo`, `workflow`, `ref_class`, `conclusion` |
| `mitoshi_ci_run_duration_seconds` | histogram | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_run_queue_seconds` | histogram | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_flaky_reruns_total` | counter | `org`, `repo`, `workflow`, `ref_class` |
| `mitoshi_ci_flaky_prs_total` | counter | `org`, `repo` |
| `mitoshi_ci_cost_minor_units_total` | counter | `org`, `repo`, `workflow`, `ref_class`, `currency` |
| `mitoshi_ci_findings_total` | counter | `org`, `repo`, `rule`, `severity` |
| `mitoshi_ci_job_runs_total` | counter | `org`, `repo`, `workflow`, `job`, `ref_class`, `conclusion` |
| `mitoshi_ci_job_duration_seconds` | histogram | `org`, `repo`, `workflow`, `job`, `ref_class` |
| `mitoshi_ci_time_to_green_seconds` | histogram | `org`, `repo`, `workflow` |
| `mitoshi_ci_default_branch_red` | gauge | `org`, `repo`, `workflow` |
| `mitoshi_ci_wasted_runner_seconds_total` | counter | `org`, `repo`, `workflow`, `reason` |
| `mitoshi_ci_runner_seconds_total` | counter | `org`, `repo`, `runner`, `os` |
| `mitoshi_ci_runner_billed_minutes_total` | counter | `org`, `repo`, `runner`, `os` |
| `mitoshi_ci_runner_cost_minor_units_total` | counter | `org`, `repo`, `runner`, `os`, `currency` |
| `mitoshi_ci_runs_in_flight` | gauge | `org`, `repo`, `state` |
| `mitoshi_ci_export_start_timestamp_seconds` | gauge | nenhum |
| `mitoshi_ci_last_run_timestamp_seconds` | gauge | nenhum |
| `mitoshi_ci_rate_limit_remaining` | gauge | `identity` |
| `mitoshi_ci_series_dropped_total` | counter | nenhum |

- A duração de uma execução vai da criação dela até o fim. O tempo de espera é o que passa até o primeiro job começar. A duração de um job é o tempo em que ele rodou, do início ao fim.
- As faixas são finas o bastante para mostrar uma piora de algumas dezenas de por cento. A duração de execuções e jobs usa 15, 30, 45, 60, 90, 120, 180, 240, 300, 420, 600, 900, 1200, 1800, 2700, 3600, 5400, 7200 e 14400 segundos. O tempo de espera usa 1, 2, 5, 10, 20, 30, 45, 60, 90, 120, 180, 300, 600, 900 e 1800 segundos. O tempo até o verde vai de 1 minuto a 7 dias.
- Uma nova tentativa instável é uma tentativa acima de 1 que terminou com sucesso. `mitoshi_ci_flaky_prs_total` conta os pull requests (uma branch cada) que precisaram de uma, uma vez por branch enquanto o Mitoshi se lembra dela (as últimas 4096).
- O custo é em unidades menores (centavos de dólar), pela tabela de preços da configuração (`cost.prices`); execuções sem preço não somam nada. Os runners próprios não custam nada na tabela, então mostram tempo de máquina e minutos cobrados, mas nenhum custo.
- `identity` é a identidade do GitHub em uso, seguida de `@` e do dono que ela atende (por exemplo `acme-app (7) @acme`), para no máximo 20 donos.
- A taxa de falha é calculada, não guardada: `sum(rate(mitoshi_ci_runs_total{conclusion=~"failure|timed_out"}[1h])) / sum(rate(mitoshi_ci_runs_total{conclusion=~"success|failure|timed_out"}[1h]))`. Execuções canceladas e puladas não entram em nenhuma das duas partes, como em todas as páginas do painel. Acrescente `ref_class="default"` para ler só a saúde da branch padrão.

### Jobs

`job` é o grupo da matriz quando o workflow define um; senão, o nome do job cortado no primeiro ` (`, então `unit (ubuntu, 1)` e `unit (ubuntu, 2)` contam como o job `unit`. Os jobs pulados não contam.

Para manter o rótulo pequeno, os 12 primeiros nomes de job de cada workflow ficam com o próprio rótulo, e todo nome que vem depois entra em `job="other"`. São os primeiros vistos, e não os 12 maiores: um contador nunca pode passar de uma série para outra, e quem lê em sequência não tem como saber antes quais serão os 12 maiores. Um workflow com mais de 12 jobs, portanto, agrupa os que chegam depois; a resposta de `/api/stats` e a tabela Jobs do painel não têm esse limite no intervalo delas.

### Tempo até o verde

`mitoshi_ci_time_to_green_seconds` registra, por workflow, os segundos da primeira execução com falha (`failure` ou `timed_out`) na branch padrão até a próxima que passou. Execuções canceladas, neutras e puladas não mudam nada, e uma que terminou fora de ordem (antes da falha que ela consertaria) é ignorada. `mitoshi_ci_default_branch_red` é 1 desde a primeira falha até essa execução verde, então também mostra uma branch que está vermelha agora. Pull requests e outras branches nunca mexem em nenhuma das duas séries.

### Desperdício

`mitoshi_ci_wasted_runner_seconds_total` soma os segundos de runner que não produziram nada novo, por `reason`: `rerun` é o tempo de máquina dos jobs que uma tentativa acima de 1 rodou ela mesma, e `cancelled` é o tempo de máquina dos jobs que terminaram cancelados. O tempo de espera não é desperdício e não conta. As execuções canceladas e puladas também estão em `mitoshi_ci_runs_total`, na `conclusion` delas.

### Runners

`runner` diz a classe da máquina, e `os` é `linux`, `windows` ou `macos`. A classe é `self-hosted` quando o job pediu isso; senão, a família do sistema com `-arm`, `-large`, `-xl` ou `-<N>-cores` quando o rótulo diz, com o número de núcleos ajustado para 2, 4, 8, 16, 32, 64 e 96 (por exemplo `linux`, `linux-arm`, `linux-8-cores`, `windows`, `macos-xl`). A lista de palavras é pequena de propósito, para que o rótulo nunca traga o nome de um runner nem um rótulo seu.

Runners fora do ar e grupos de runners não são exportados. O GitHub só os lista em uma API separada, que o Mitoshi não chama, e os dados de execução que ele lê não dizem quais runners existem mas ficaram parados. O que o Mitoshi consegue dizer é o lado da demanda: `mitoshi_ci_runs_in_flight` e o histograma do tempo de espera.

### Tamanho da fila e idade dos dados

`mitoshi_ci_runs_in_flight` conta as execuções de cada repositório que estão `queued` (na fila, esperando ou pendentes) ou `running` (em andamento), lidas da lista ao vivo a cada coleta, sem acumular. A janela são as execuções mais novas que o servidor guarda por repositório, então é uma medida do momento, e não um histórico.

`mitoshi_ci_export_start_timestamp_seconds` é quando os contadores começaram (execuções que terminaram antes disso nunca são exportadas), e `mitoshi_ci_last_run_timestamp_seconds` é quando terminou a última execução exportada (ausente até haver uma). `time() - mitoshi_ci_last_run_timestamp_seconds` é a idade dos dados, então uma exportação parada vira um alerta, e não um palpite. O painel mostra os mesmos dois fatos na faixa que diz a idade dos dados, a partir de `GET /api/config`.

### Rótulos e número de séries

Os rótulos são limitados de propósito: não há rótulo de execução, número de execução, id de job, branch, pessoa nem commit. Os que variam são `org`, `repo`, `workflow`, `ref_class` (3 valores), `job` (no máximo 13 por workflow), `reason` (2), `runner` e `os` (uma lista curta e fixa), `state` (2) e `conclusion` (as do GitHub, com o resto em `other`). O total de séries tem um limite de 10000; acima dele, séries novas são recusadas e contadas em `mitoshi_ci_series_dropped_total`, então crie um alerta para quando esse número passar de 0.

As séries de CI contam a partir do início do processo. Um reinício zera os contadores, o que o Prometheus lê como um recomeço normal; `rate()` e `increase()` lidam com isso.

## OTLP

```yaml
exports:
  otlp:
    endpoint_env: MITOSHI_OTLP_ENDPOINT
    headers_env: MITOSHI_OTLP_HEADERS
    traces: true
    metrics: true
    batch: 64
    flush_s: 15
```

| Chave | Significado |
| --- | --- |
| `endpoint_env` | a variável com o endereço de base; `/v1/traces` e `/v1/metrics` são acrescentados |
| `headers_env` | a variável com pares `name=value` separados por vírgulas, o formato de `OTEL_EXPORTER_OTLP_HEADERS`; os valores podem vir com a codificação de URL (percent-encoding) |
| `traces`, `metrics` | quais sinais enviar, os dois `true` no início, pelo menos um |
| `batch` | execuções por requisição de traces, de 1 a 1000, no início 64 |
| `flush_s` | a maior espera antes de um lote incompleto ser enviado, de 1 a 3600, no início 15 |

O conteúdo é OTLP/HTTP em JSON (`Content-Type: application/json`), com o recurso `service.name=mitoshi` e o escopo `mitoshi`.

- **Traces.** Um trace por tentativa de execução: um span da execução (nome do workflow, conclusão, repositório, branch, evento, segundos de espera, custo, número de achados), um span filho por job (nome do runner, grupo, sistema, rótulos, segundos de espera, minutos cobrados, conclusão) e um neto por etapa iniciada (número, tipo, conclusão). As medições do sampler vão resumidas como atributos nos spans de job e de etapa (`mitoshi.runner.cpu.avg_pct`, `.cpu.p95_pct`, `.memory.peak_pct`, `.memory.peak_bytes`, `.iowait.avg_pct`), e não uma por uma. Cada achado é um evento `finding` no span da execução, com a regra, a gravidade, o título, o alvo e o que aconteceu (`mitoshi.finding.*`). Os ids de trace e de span vêm do repositório, do id da execução e da tentativa, então uma requisição repetida leva os mesmos ids.
- **Métricas.** As séries da tabela acima, com os mesmos nomes e rótulos, como somas acumuladas, histogramas e medidas do momento, enviadas a cada lote quando algo mudou. O `mitoshi_ci_runs_in_flight` é uma leitura do momento, então vai em todos os lotes.
- **Entrega.** A leitura nunca espera: uma execução vai para uma fila de tamanho limitado e é descartada, com um aviso, quando a fila está cheia. São até 4 tentativas, com espera de 1 s, 2 s e 4 s (`Retry-After` é respeitado, com um máximo de 30 s), em erros de rede, 408, 425, 429 e 5xx; outros 4xx são finais. Redirecionamentos não são seguidos. Ao desligar, uma última tentativa envia o que falta. As linhas de log não trazem nem o endereço nem os cabeçalhos.

O que foi testado: os conteúdos são fixados por arquivos de referência em `internal/export/testdata`. O que não foi conferido com cada fornecedor: o Grafana Alloy e o OpenTelemetry Collector aceitam esse JSON no receptor OTLP/HTTP deles; confira se o receptor do seu fornecedor (Datadog, Honeycomb, Tempo, Mimir) aceita `application/json` antes de depender dele.

## Ferramentas de incidentes

Uma ferramenta de incidentes é mais um tipo de [destino](CONFIG.md#sinks), ao lado de `webhook`, `slack`, `teams` e `generic`, com os mesmos eventos em `on` e as mesmas regras de entrega (fila limitada, 4 tentativas, sem redirecionamentos, nunca o endereço nem um segredo no log).

| `type` | Chaves | Abre | Resolve |
| --- | --- | --- | --- |
| `incident_io` | `url_env` (o endereço HTTP da fonte de alertas), `token_env` (token bearer) | POST com `status: firing` | POST com `status: resolved`, mesma `deduplication_key` |
| `pagerduty` | `routing_key_env`; `url_env`, se quiser trocar o endereço do Events v2 | `event_action: trigger` | `event_action: resolve`, mesma `dedup_key` |
| `opsgenie` | `token_env` (GenieKey); `url_env`, se quiser o endereço da UE ou de um proxy | cria um alerta com `alias` | `POST <base>/<alias>/close?identifierType=alias` |

```yaml
sinks:
  - { type: incident_io, url_env: MITOSHI_INCIDENT_URL, token_env: MITOSHI_INCIDENT_TOKEN, on: [failure, "finding:high"] }
  - { type: pagerduty, routing_key_env: MITOSHI_PD_ROUTING_KEY, on: [failure] }
  - { type: opsgenie, token_env: MITOSHI_OPSGENIE_KEY, on: [failure] }
```

- A chave que evita repetição é `mitoshi:<repo>:<workflow>:<rule>`, em que `<rule>` é `failure` para uma execução com falha ou o id do detector (`PAR001`) para um achado. Falhas repetidas de um workflow atualizam um incidente só, em vez de abrir muitos. O GitHub dá um nome novo a cada tentativa de uma atualização do Dependabot, então ela conta pelo que atualiza, como `Dependabot: npm in /web for vite`, e a próxima tentativa que passa resolve o incidente. Uma chave com mais de 255 caracteres é trocada pelo SHA-256 dela.
- Uma execução que termina em `success` resolve todos os incidentes que o Mitoshi abriu para o mesmo repositório e workflow cuja regra não disparou de novo nela.
- Os [eventos de testes de navegador](CONFIG.md#browser-tests) têm um incidente por repositório: `mitoshi:<repo>:broken_test` se fecha quando todos os testes para os quais foi aberto voltaram a passar (ou foram para a quarentena), e `mitoshi:<repo>:flaky_rate` quando a taxa ficou no número ou abaixo dele por 20 execuções. Eles correspondem a `high` e `medium`.
- As gravidades correspondem às da ferramenta: `critical` a `critical` no PagerDuty e P1 no Opsgenie, `high` e uma execução com falha a `error` e P2, `medium` a `warning` e P3, e as menores a `info` e P4 ou P5.
- Um incidente segue a execução mais nova. Uma execução verde só resolve o que uma anterior abriu, e uma com falha que terminou antes da última verde não abre nada, seja qual for a ordem em que são lidas. Uma execução verde cujos achados não foram lidos só resolve `failure`.
- Os incidentes abertos ficam na memória (no máximo 4096 por destino). Depois de um reinício o Mitoshi não sabe o que abriu, então um incidente que ficou aberto no reinício é fechado na ferramenta, e não pela próxima execução verde.
- O [`mitoshi analyze`](guide/10-cli-tui-mcp.md#tell-the-team-when-a-run-ends) lê uma execução e termina, então não sabe o que está aberto. Uma execução com falha abre o incidente do workflow dela, e uma verde sempre envia a mensagem que o resolve, haja ou não um aberto. Ele nunca resolve o incidente de um achado, e toma a execução que você indica como a mais nova.
- A chave não inclui a branch. Uma execução verde de uma branch resolve um incidente aberto por outra branch do mesmo workflow; deixe uma ferramenta de incidentes saber só de workflows que rodam na sua branch padrão.

## Quadro do Grafana

`deploy/grafana/mitoshi-ci-fleet.json` (versão 2) tem `schemaVersion` 39 (Grafana 11.0) e carrega no Grafana 11 e 12, que o convertem para o formato novo. O quadro mantém o `uid` dele, então importá-lo por cima da versão 1 o troca no lugar.

Variáveis: `datasource` (tipo Prometheus), `org`, `repo`, `workflow`, `ref_class` (escolha múltipla com All, para ler a branch padrão, os pull requests e o resto separados), `job`, `compare` e `mitoshi_url`. `compare` escolhe o período anterior (`1d` ou `1w`, no início `1w`) para os blocos que comparam agora com antes, porque o PromQL precisa de um `offset` fixo. `mitoshi_url` é o endereço de base do seu Mitoshi (no início `http://localhost:8080`); ponha ali o endereço que as pessoas usam, já que os links dos dados abrem o painel nele.

Linhas e blocos:

| Linha | Blocos |
| --- | --- |
| Top | a taxa de falha e a duração das 5% mais lentas, cada uma com o período anterior e a mudança; execuções, custo, novas tentativas instáveis; quando a exportação começou e há quanto tempo foi a última execução exportada |
| Default branch | a taxa de falha, vermelho ou verde agora, o tempo até o verde de costume e o das 10% mais lentas, uma linha do tempo vermelha e verde por workflow, o tempo até o verde por workflow |
| Reliability | a taxa de falha por repositório, as execuções por conclusão, a taxa de falha e as execuções por tipo de branch, os achados por regra e gravidade |
| Speed | o mapa de calor da duração, a duração de costume e a das 5% mais lentas ao longo do tempo, os workflows mais lentos |
| Jobs | os jobs mais lentos, a taxa de falha dos jobs, a duração das 5% mais lentas de um job ao longo do tempo |
| Flaky reruns | a taxa de instabilidade por repositório, a branch padrão contra os pull requests, os pull requests atingidos, as novas tentativas instáveis por repositório |
| Waste | o tempo de máquina desperdiçado por motivo e por workflow, as execuções canceladas e puladas |
| Runners | os minutos de runner, os minutos cobrados e o custo por classe de runner e sistema |
| Queue and capacity | as execuções em andamento por estado, o tempo de espera de costume e o das 5% mais lentas, as que estão na fila agora |
| Cost and quota | o custo por repositório, o limite do GitHub por identidade |

Anotações marcam quando a REG001 (um job ou uma etapa demorou mais que o de costume) disparou e quando uma branch padrão ficou vermelha. Os links nas séries e nas tabelas abrem a página do Mitoshi correspondente (a frota, as execuções, os pull requests ou as tendências do repositório) com o intervalo de tempo do quadro, `var-workflow` e `var-ref`, e nunca o id de uma execução: as séries não têm nenhum, e é no Mitoshi que se lê uma execução sozinha.

Quando as séries chegam por OTLP no Mimir ou no Grafana Cloud, os nomes e os rótulos são os mesmos da tabela do Prometheus, então o mesmo quadro funciona.

## Regras de alerta

`deploy/grafana/mitoshi-ci-alert-rules.json` é um conjunto para começar, no formato de provisionamento de alertas do Grafana (`apiVersion: 1`): um grupo `mitoshi-ci` na pasta `Mitoshi`, avaliado a cada minuto. Os limites são exemplos para ajustar, e não recomendações para os seus repositórios.

| Regra | Dispara quando | Por |
| --- | --- | --- |
| `mitoshi-default-branch-failure-rate` | a taxa de falha em `ref_class="default"` por repositório, em 1 hora, passa de 0.3 | 15 min |
| `mitoshi-default-branch-red` | um workflow na branch padrão está vermelho | 1 hora |
| `mitoshi-run-duration-regression` | as 5% mais lentas do último dia levam mais de 1,5 vez o que levavam uma semana antes (p95) | 30 min |
| `mitoshi-queue-p95` | as 5% mais lentas em 15 minutos esperam mais de 300 segundos (p95) | 15 min |
| `mitoshi-series-dropped` | alguma série foi recusada pelo limite | 5 min |
| `mitoshi-export-stale` | nenhuma execução foi exportada em 24 horas (uma série que falta também alerta) | 5 min |

Cada consulta cita a fonte de dados pelo marcador `${MITOSHI_PROMETHEUS_UID}`; troque-o pelo uid da sua fonte Prometheus antes de provisionar (as consultas de alerta não podem usar variáveis do quadro). As outras regras tratam "sem dados" como saudável, para que um repositório parado não acorde ninguém.

Não conferido em um Grafana de verdade: importar o quadro, desenhar cada bloco e provisionar as regras. Confira os dois antes, em uma pasta de teste.

## Painel e API

O painel lê os mesmos fatos da API dele, para a janela que o servidor guarda (as execuções mais novas de cada repositório, cerca de 30), então um número ali diz quantas execuções contou e mostra "not enough runs" (poucas execuções) em vez de um zero. `GET /api/runs` aceita `ref=default|pr|other`, `GET /api/stats` devolve os jobs e os runners de uma janela, e `GET /api/config` lista as exportações com `since`, `observed` e `grafana_url`. Os detalhes estão em [CONTRACT.md](../CONTRACT.md).

A classificação por teste (`GET /api/tests`) não tem uma série exportada. O nome de um teste é um rótulo sem limite de valores (milhares de nomes por repositório, trocados a cada refatoração), que é justamente a explosão que o limite do rótulo de job acima evita, e um contador por teste também precisaria do relatório de cada execução, e não da janela que o painel lê. Use a classificação do painel ou carregue os arquivos JUnit em um banco feito para dados de testes.
