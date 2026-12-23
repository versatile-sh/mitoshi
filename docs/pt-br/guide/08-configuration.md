# Configuração

<!-- description: O arquivo mitoshi.yaml: os limites dos detectores, as suas regras, os destinos de avisos, o orçamento, o que é um deploy e o quadro da Home. -->

O Mitoshi funciona sem nenhuma configuração. Acrescente um `mitoshi.yaml` (ou `.yml`, `.json`) à raiz do repositório, ou passe qualquer arquivo com `--config`, para ajustar os detectores, escrever as suas regras, ligar detectores externos, enviar avisos e montar o quadro. A referência completa é o [CONFIG.md](../CONFIG.md); o esquema JSON, para o editor completar as chaves, é o [config.schema.json](../../config.schema.json).

## Onde o arquivo é lido

| Comando | Como |
|---|---|
| `serve`, `watch`, `analyze` | `--config <file>`, senão `mitoshi.yaml`, `.yml` ou `.json` na pasta em que o comando roda |
| `server` | A chave `actions_config` da configuração JSON do servidor |

A leitura é estrita. Uma chave desconhecida, um tipo errado ou um valor inválido impede o início e lista cada problema como `file:line: message`. O YAML aceito é uma parte da linguagem: mapas e listas em bloco ou em linha, textos simples e entre aspas, comentários; sem âncoras, tags, textos em bloco nem tabulações.

## Uma mudança não precisa de reinício

O `serve` e o `server` acompanham o arquivo: uma mudança salva vale cerca de dois segundos depois, e `kill -HUP <pid>` o lê na hora. Um arquivo com um erro não muda nada. O último certo continua valendo, e o log e **Settings, General** dizem qual linha está errada. Três chaves esperam por um reinício (`github.actions.write`, `github.actions.approve` e `polling.sync`) e dizem isso nos mesmos lugares. O que vale na hora, e o que uma opção da linha de comando substitui, está na [referência](../CONFIG.md#a-change-takes-effect-at-once).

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
  - { type: slack, url_env: MITOSHI_SLACK_URL, on: [failure, "finding:high"] }

dashboard:
  panels:
    - { id: runs, type: runs, span: 8 }
    - { id: trend, type: trend, repo: acme/app, span: 4 }

features: { prs: true, logs: true, diagnosis: true, graph: true, cards: true }
```

Confira antes de guardá-lo em qualquer lugar:

```sh
mitoshi config check
```

[Ele](10-cli-tui-mcp.md#config) aponta cada erro pela linha e termina com 1, e lista as variáveis que o arquivo cita e esta máquina não tem.

## Limites

`thresholds.<DETECTOR>.<key>` troca um número; as chaves que você deixa de fora ficam com o valor do início.

| Detector | Chaves | No início |
|---|---|---|
| PAR001 divisão desigual | `ratio`, `gap_s` | 1.25, 30 |
| PAR004 uma etapa longa | `ratio`, `min_s` | 0.5, 120 |
| PAR006 espera por uma máquina | `min_s` | 60 |
| QUE001 esperas longas, dos 5% mais lentos dos jobs | `p95_s`, `min_jobs` | 120, 3 |
| REL003 perto do limite de tempo | `ratio` | 0.85 |
| REG001 mais lento que o de costume | `pct`, `min_s`, `history_runs` | 15, 20, 10 |
| REG001, gravidade alta | `high_s`, `high_pct`, `high_pct_s` | 300, 100, 60 |
| REG001, gravidade média | `medium_s`, `medium_pct`, `medium_pct_s` | 120, 50, 20 |
| CST001 custo | `budget_usd` (0 desliga) | 0 |
| CAC001 custo do cache | `step_min_s`, `total_min_s` | 30, 60 |
| RES001 máquina parada | `min_job_s`, `cpu_avg_pct`, `min_cores` | 120, 25, 4 |
| SET001 preparação demorada | `share`, `min_job_s` | 0.25, 60 |
| qualquer detector | `min_saving_s`: descarta os achados que economizam menos segundos | desligado |

Um job ou uma etapa mais lenta que o de costume recebe a gravidade pelo tempo que perdeu, o de agora menos o de costume, e a porcentagem só ajuda:

- `high` quando perdeu `high_s` segundos ou mais, ou quando levou pelo menos `high_pct` por cento a mais que o de costume e perdeu `high_pct_s` segundos ou mais.
- `medium` pelos mesmos dois caminhos, com `medium_s`, ou `medium_pct` e `medium_pct_s`.
- `low` para o resto do que passa de `pct` e `min_s`.

Assim, uma etapa que foi de 2 s para 47 s é `medium`, e um job que perdeu dez minutos com 40% é `high`.

`disable` aceita ids de detectores, também os das suas regras e dos detectores externos.

## Regras

Uma regra vira um detector; nenhum código roda. Os campos de `when`: `step_name`, `job_name` (expressão regular RE2), `conclusion`, `duration_s`, `pct_of_job`, `cpu_p95`, `mem_peak_pct`, `queue_s`. Os campos de número aceitam uma comparação entre aspas, como `">120"` ou `"<=5"`. Todos os campos de um `when` precisam ser verdade. O `id` começa com uma letra maiúscula e não pode ser igual ao de um detector embutido. `severity` é `critical`, `high`, `medium`, `low` ou `info`. Os achados trazem `"source": "rule"`.

## Detectores externos

```yaml
detectors:
  - exec: ./tools/my-detector
    args: ["--strict"]
    id: EXT:mine
```

O programa recebe uma linha JSON na entrada (`mitoshi/external/1`) e imprime um objeto JSON de achado por linha. Os limites: 5 s, 1 MiB de saída, 500 achados, sem shell, um ambiente mínimo e sem token. Eles só rodam a partir de um arquivo passado com `--config`, então clonar um repositório nunca roda os programas dele.

## Extensões

Uma pasta no diretório de [extensões](31-extensions.md) acrescenta regras, programas detectores, leitores de testes, destinos de avisos (`sinks`), blocos, preços ou links, e vale sem reiniciar. A seção `extensions` do arquivo diz onde fica esse diretório e o que uma extensão pode fazer.

## Destinos

Os lugares que ficam sabendo de uma execução são a lista `sinks`.

Os lugares que ficam sabendo de uma execução são a lista `sinks`.

```yaml
sinks:
  - { type: webhook, url_env: MITOSHI_HOOK_URL, secret_env: MITOSHI_HOOK_SECRET, on: [failure, regression] }
```

`type` é `webhook` (JSON assinado), `slack`, `teams`, `generic` ou uma ferramenta de incidentes (`incident_io`, `pagerduty`, `opsgenie`), que abre um alerta em uma falha e o resolve quando o workflow volta a passar; configure as ferramentas de incidentes, as métricas do Prometheus e o OTLP como em [EXPORT.md](../EXPORT.md). O endereço é um segredo, então ele é lido da variável de ambiente indicada em `url_env` e tem de ser `https`. `on` aceita `failure`, `regression`, `finding:<severity>`, `broken_test` e `flaky_rate:<0-99>`. Cada evento é enviado uma vez por destino e tentativa de execução, com novas tentativas de envio e um cabeçalho de assinatura; os detalhes e o formato do corpo estão em [CONFIG.md](../CONFIG.md#sinks). O [`analyze`](10-cli-tui-mcp.md#tell-the-team-when-a-run-ends) também avisa os destinos, em um job do GitHub Actions ou com `--notify`.

### Confira se uma mensagem é do Mitoshi

`secret_env` indica a variável com um segredo que só o Mitoshi e o seu programa conhecem. Uma mensagem de `webhook` é assinada com ele: o cabeçalho `X-Versatile-Signature` é feito do segredo, da hora em `X-Versatile-Timestamp` e do corpo. Em Node.js:

```js
import { createHmac, timingSafeEqual } from 'node:crypto'

export const fromMitoshi = (secret, headers, body) => {
  const time = headers['x-versatile-timestamp']
  const want = Buffer.from('sha256=' + createHmac('sha256', secret).update(`${time}.`).update(body).digest('hex'))
  const got = Buffer.from(headers['x-versatile-signature'] ?? '')
  return got.length === want.length && timingSafeEqual(got, want) && Math.abs(Date.now() / 1000 - time) < 300
}
```

`headers` são os do pedido e `body` é o que chegou, antes que algo o leia como JSON. Uma mensagem com mais de cinco minutos é recusada, então ninguém consegue enviar uma antiga outra vez. Quando o Mitoshi tenta de novo, a mensagem traz o mesmo `X-Versatile-Delivery`, então o seu programa pode ignorar a segunda.

Para receber uma mensagem agora, com o `mitoshi serve` rodando, envie um teste pela página **Alerting** ou com uma chamada:

```sh
curl -X POST -H 'Content-Type: application/json' http://127.0.0.1:7788/api/settings/sinks/webhook-1/test
```

`webhook-1` é o `name` do destino ou, sem ele, o tipo e o lugar dele na lista. A resposta traz o que o seu programa respondeu.

## Issues e selos

`issues` indica um projeto do Jira em que uma [issue nova sobre um teste que falhou](27-end-to-end-tests.md#open-an-issue) pode ser aberta, e `badges` lista os repositórios cujo [selo](27-end-to-end-tests.md#a-badge-for-a-readme) qualquer pessoa pode ver sem login. Os dois ficam desligados até você acrescentá-los, e os dois são recusados em um arquivo encontrado pelo nome na pasta em que o programa roda: passe o arquivo com `--config`. As chaves estão em [CONFIG.md](../CONFIG.md#issues).

## Orçamento e deploys

```yaml
cost:
  budget: { monthly_usd: 400, repos: { acme/shop: 120 } }
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
```

`cost.budget` é quanto um mês do calendário pode custar; [custo de CI](25-ci-cost.md) compara com ele o que foi gasto e a previsão, e não para nada. `delivery` diz o que conta como um deploy de um repositório em [entregas](29-delivery.md): um environment do GitHub, um workflow ou uma branch. As chaves estão em [CONFIG.md](../CONFIG.md#monthly-budget).

## Quadro e partes do painel

`dashboard.panels` monta a aba **Dashboard** da Home para todos. **Arrume um quadro no navegador, abra a lista atrás do nome dele na aba e escolha Copy as configuration**: é esta parte do arquivo, pronta para colar. Os blocos preenchem linhas de 12 colunas, da esquerda para a direita, e dividem a altura da janela, então a página nunca rola; sem nenhum, a aba mostra um arranjo próprio. Um bloco tem um `id` único em minúsculas, um `type` ([um de cerca de 100 blocos](../CONFIG.md#dashboardpanels)), um `repo` opcional (`owner/name`), um `span` de 1 a 12 (no início 12) e uma altura opcional, `height`, em porcentagem; um `stack` põe linhas de blocos no lugar de um bloco. Em um servidor do time, maintainers e administradores podem dividir [mais quadros](03-the-portal.md) com todos pelo painel, sem este arquivo. `features` desliga partes: as páginas `prs`, `logs`, `diagnosis` e `graph`, e `cards`, a [imagem que um link mostra em um chat](03-the-portal.md#the-card-of-a-link). Todas começam ligadas.
