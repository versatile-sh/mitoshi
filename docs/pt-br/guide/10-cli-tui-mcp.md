# CLI, TUI e MCP

<!-- description: Todos os comandos do Mitoshi com as opções, o valor de início e o código de saída de cada um, e as ferramentas do servidor MCP para agentes. -->

`mitoshi` sozinho imprime por onde começar e todos os comandos:

```text
Mitoshi shows the runs of GitHub Actions live, and finds what is slow, broken or flaky.

Start here:
  mitoshi serve --open     the dashboard of your repositories, in the browser
  mitoshi analyze          why the newest run of the branch you are on failed

On this machine:
  serve           the dashboard of your repositories
  watch           the dashboard, opened on one run
  tui             the same runs in the terminal
  analyze         why a run failed, as text, data or a prompt
  tests           the tests that fail, are flaky or slow, and the ones set aside
  mcp             the same answers for an AI agent
  run             run commands or a workflow job here, recorded
  extension       write, check and list extensions
  config          the mistakes of a configuration, by their line
  doctor          why something does not work, and what helps
  token           the token to send data to a server
  app             a GitHub App for serve, instead of your token
  completion      let the TAB key finish commands in your shell

In a job of GitHub Actions:
  sample          record CPU, memory, disk and tests while it runs

For a team:
  server          the server of a team
  login           sign in to it
  logout          sign out of it
  auth            test the sign-in providers of a configuration
  access          who can read a repository, and which GitHub account is whose
  migrate         apply the pending migrations of its database
  backup          write a backup
  restore         restore one into an empty database
  support-bundle  one file to send when you ask for help

Something does not work? mitoshi doctor says why.
mitoshi <command> --help shows its flags. mitoshi version prints the version.
```

`mitoshi <command> --help` (ou `-h`, ou `mitoshi help <command>`) mostra exemplos para copiar e as opções de um comando, e termina com 0. Um comando, uma opção ou um argumento errado imprime uma linha que diz o que digitar no lugar e termina com 2. As opções ficam antes ou depois das outras palavras, como `--flag value` ou `--flag=value`.

Os comandos que leem o GitHub pegam o token de `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` e depois de `gh auth token`. O `gh` CLI guarda um token para cada GitHub, e um comando só pede a ele o do GitHub que vai ler: o github.com, o de `--api-url` ou, em um job, o que o GitHub Actions indica em `GITHUB_API_URL`. O token vai nos pedidos a esse GitHub e a mais nenhum lugar.

## serve

`mitoshi serve [flags]` inicia o painel nesta máquina e diz onde ele está, quais repositórios segue e com que conta lê o GitHub:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

| Opção | No início | Significado |
|---|---|---|
| `--open` | `false` | Abre o painel no seu navegador |
| `--repo` | | Segue este repositório, como `owner/name`; pode se repetir |
| `--discover` | `true` | Segue todos os repositórios que o seu token pode ver. `--discover=false` segue só os de `--repo` |
| `--org` | | Desses, segue só os desta organização ou pessoa; pode se repetir |
| `--max-repos` | `100` | Desses, segue no máximo este número, os com push mais recente primeiro. Os de `--repo` não contam |
| `--addr` | `127.0.0.1:7788` | O endereço em que escuta; a porta 0 pega uma livre. Um endereço que outras máquinas alcançam precisa de `--allow-remote` |
| `--allow-remote` | `false` | Deixa `--addr` ser um endereço desses; o painel então pede um token de acesso, e o `serve` imprime o link que conecta um navegador |
| `--sync` | `on-demand` | `on-demand` lê o GitHub só quando você abre uma página, aperta atualizar ou escolhe um intervalo; `background` também lê de tempos em tempos |
| `--fast` | `3s` | Com `--sync=background`, o tempo entre duas leituras de um repositório enquanto uma execução dele está em andamento |
| `--slow` | `15s` | Com `--sync=background`, o tempo entre duas leituras de qualquer outro repositório |
| `--github-budget` | `20` | A porcentagem do seu limite por hora do GitHub que o Mitoshi pode usar; o resto é seu |
| `--api-budget` | `3000` | Quantas requisições por hora os repositórios de `--discover` podem custar; a leitura fica mais lenta para não passar disso |
| `--api-url` | `$GITHUB_API_URL`, senão `https://api.github.com` | O endereço da API do GitHub, para o GitHub Enterprise Server |
| `--store` | `file:$XDG_STATE_HOME/mitoshi/store` | Guarda o que foi lido em `memory`, `file:<folder>` ou um endereço `postgres://` (também `MITOSHI_DATABASE_URL`) |
| `--config` | | `mitoshi.yaml` ou `.json` ([configuração](08-configuration.md)); sem ele, o desta pasta |
| `--verbose` | `false` | Imprime também cada requisição ao painel. Sem isso, só os avisos são impressos |

Quando a porta está ocupada, o `serve` diz se o Mitoshi já está lá, e `--addr 127.0.0.1:0` inicia um segundo em uma porta livre.

## watch

`mitoshi watch [<run>]` abre o painel em [uma execução](#say-which-run). Ele aceita as opções do `serve`, segue só o repositório da execução, abre o navegador (`--open` é `true`) e lê a execução de novo enquanto ela anda (`--sync` é `background`; com `--sync=on-demand` ele só lê o GitHub quando você atualiza).

## tui

`mitoshi tui [<run> | owner/name] [flags]` mostra os dados ao vivo dentro do terminal. Dentro de um clone ele não precisa de mais nada: lista as execuções daquele repositório. `owner/name` lista outro, e [uma execução ou um pull request](#say-which-run) abre essa execução. Quando não dá para ler um repositório, a lista diz por quê.

| Opção | No início | Significado |
|---|---|---|
| `--repo` | | Um repositório para listar, como `owner/name`; pode se repetir |
| `--server` | | Lê do servidor do time neste endereço, com a sessão de `mitoshi login` |
| `--api-url` | `$GITHUB_API_URL`, senão `https://api.github.com` | O endereço da API do GitHub, para o GitHub Enterprise Server |

Com `--server https://mitoshi.example.com` e sem `--repo`, ele lista os repositórios que o servidor mostra para a sua conta. As execuções se atualizam a cada poucos segundos. Se o servidor recusa a sessão, a linha de erro diz para rodar `mitoshi login --server URL` de novo.

Uma execução que falhou abre no quadro "why it failed" (por que falhou): a causa, o arquivo e a linha, e as linhas do log em volta. O job vermelho já vem escolhido, e as etapas dele aparecem em volta da que falhou.

| Tecla | Lista de execuções | Execução |
|---|---|---|
| `j` `k`, setas | mover | mover no quadro com foco |
| `g` `G` | primeira, última | |
| `enter` | abrir a execução | em um job vermelho: por que falhou |
| `p` | os pull requests abertos, com os checks deles | |
| `a` `r` `f` `s` | todas, em andamento, com falha, com sucesso | |
| `/` | buscar | |
| `tab`, `shift+tab` | | passar de um quadro a outro: jobs, achados, por que falhou |
| `c` | | copiar o JSON da análise (OSC 52, funciona por SSH) |
| `q`, `esc` | sair, limpar a busca | voltar à lista |
| `?` | ajuda | ajuda |
| `ctrl+c` | sair | sair |

`NO_COLOR` ou `TERM=dumb` desligam as cores. As telas e o desenho delas: [TUI.md](../TUI.md).

## analyze

`mitoshi analyze [<run>] [flags]` diz por que uma execução falhou, para onde foi o tempo dela e o que mudar. Em um terminal, ele imprime texto para uma pessoa. Em um arquivo ou em um pipe, escreve JSON.

```sh
mitoshi analyze
mitoshi analyze owner/name#12 --format prompt | claude -p
mitoshi analyze https://github.com/owner/name/actions/runs/123 | jq -r '.failures[] | "\(.job): \(.title)"'
```

### Diga qual execução

O `analyze`, o `watch` e o `tui` aceitam o que você tem à mão:

| Você dá | Você recebe |
|---|---|
| Nada, dentro de um clone | A execução mais nova da branch em que você está. O `tui` lista as execuções do repositório |
| `https://github.com/owner/name/actions/runs/123` | Essa execução. O endereço de um dos jobs ou de uma das tentativas dela, ou da página dela no Mitoshi, faz o mesmo |
| `123`, dentro de um clone | A execução com esse número, o que fica no fim do endereço dela |
| `owner/name#12`, `#12` dentro de um clone, ou o endereço de um pull request | A execução mais nova do pull request |
| `owner/name` | A execução mais nova do repositório. O `tui` lista as execuções dele |
| O endereço de uma branch, de um commit ou de um workflow na página Actions | A execução mais nova dali |

Um commit costuma iniciar vários workflows. Nesse caso vale a execução que falhou; se nenhuma falhou, uma que ainda está em andamento; senão, a mais nova. Uma linha na saída de erros diz qual execução é e como as outras terminaram, então a saída traz só a resposta.

O repositório de um clone é o que `gh repo set-default` escolheu; se não houver, o remoto que a branch segue; senão, `origin`.

### As opções do analyze

| Opção | No início | Significado |
|---|---|---|
| `--format` | `text` em um terminal, senão `json` | `text` para uma pessoa, `json` para um programa, `md` para um relatório em Markdown, ou `prompt`, que pede a correção a um agente de IA |
| `--fail-on` | | Termina com 3 quando existe um achado de gravidade `critical`, `high`, `medium`, `low` ou `info`, ou acima dela |
| `--summary` | `false` | Acrescenta o Markdown ao `$GITHUB_STEP_SUMMARY` |
| `--comment` | `false` | Mantém um comentário do pull request em dia (precisa de `pull-requests: write`) |
| `--status` | `false` | Publica os testes da execução como um status de commit que uma regra de branch pode exigir (precisa de `statuses: write`) |
| `--notify` | ligada em um job do GitHub Actions, desligada fora dele | Envia esta execução para os [destinos](21-alerting.md) (`sinks`) da configuração. `--notify=false` impede isso em um job. Quem digita o comando não avisa ninguém, e uma linha no stderr diz isso quando há um destino para a execução. Não vale com `--server`, que avisa os destinos dele |
| `--status-name` | `mitoshi / tests` | O nome desse status, com no máximo 100 caracteres; dê um próprio a cada workflow |
| `--quarantine` | | Um arquivo com os testes em quarentena, ou `-` para a entrada padrão: o que [`mitoshi tests quarantine list --format json`](#tests) imprime. As falhas deles aparecem e não contam. Não combina com `--server`, que tem a própria lista |
| `--min-interface-coverage` | | Termina com 3 quando os testes de navegador usaram menos que esta porcentagem dos controles da [interface](30-interface-and-accessibility.md#limits), ou quando a execução não diz |
| `--max-new-a11y` | | Termina com 3 quando a execução tem mais [problemas novos de acessibilidade](30-interface-and-accessibility.md#limits) que este número, ou quando não diz |
| `--server` | | Lê a execução do servidor do time neste endereço, com a sessão de `mitoshi login`. `--comment`, `--status` e os dois limites da interface precisam do GitHub e não combinam com ele |
| `--api-url` | `$GITHUB_API_URL`, senão `https://api.github.com` | O endereço da API do GitHub, para o GitHub Enterprise Server |
| `--config` | | O arquivo de configuração |

```sh
mitoshi analyze https://github.com/owner/name/actions/runs/123 --fail-on high --format md
```

Código de saída: `0` deu certo (também no `--help`), `1` falha ao rodar (sem token, um erro da API, um comentário ou um status que não foi enviado), `2` erro de uso, `3` um achado chegou à gravidade de `--fail-on`, ou um limite da interface não foi cumprido; o motivo sai na saída de erros. Testes que falharam não mudam o código: quem diz isso é o status.

Com `--format md`, `--summary` ou `--comment`, o texto também traz o que a execução mudou na [interface e na acessibilidade dela](30-interface-and-accessibility.md#in-the-pull-request), quando os testes deixam esses arquivos.

O comando também lê os relatórios de teste da execução, [de qualquer ferramenta](27-end-to-end-tests.md#every-other-stack), e os da execução com que ela é [comparada](27-end-to-end-tests.md#what-a-change-did), a partir dos artefatos delas:

- `md`, o resumo e o comentário começam com o que a mudança fez com os testes e depois dizem por que a execução falhou.
- `json` começa com `status`, `conclusion` e `failures`: uma entrada para cada causa, com `job`, `step`, `job_url`, `kind`, `title`, `file`, `line`, `excerpt` (linhas do log) e `hint`.
- `json` traz o que a mudança fez com os testes em `tests`: `runs`, uma comparação por ferramenta, como em [`GET /api/run/e2e/compare`](../../CONTRACT.md#a-test-suite-and-its-base), e `causes`, por que os testes falharam. Quando os relatórios não puderam ser lidos, `tests.error` diz isso.
- `prompt` traz os testes que falharam, agrupados por causa, cada um com o texto de uma falha.
- A cor do status segue [`tests.limits`](../CONFIG.md#tests).

### No último job de um workflow

Um job depois de todos os outros mantém em dia o comentário e o status de um pull request:

```yaml
  test-report:
    if: ${{ always() }}
    needs: [unit, e2e]
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
      pull-requests: write
      statuses: write
```

`needs` cita todos os outros jobs do workflow. As etapas, as regras do status e um segundo workflow para pull requests de forks estão em [resultados dos testes](27-end-to-end-tests.md#in-the-pull-request).

### Avisar o time quando uma execução termina

Um workflow à parte pode avisar os seus [destinos](21-alerting.md). Ele começa quando o outro termina. Um job da própria execução chega cedo demais: ela ainda não tem resultado, e uma linha no stderr diz que os destinos não foram avisados de como ela terminou.

```yaml
name: tell the team
on:
  workflow_run:
    workflows: [ci]
    types: [completed]
permissions: {}
jobs:
  tell:
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$RUN_URL" --config mitoshi.yaml --format md --summary
        env:
          RUN_URL: ${{ github.event.workflow_run.html_url }}
          GH_TOKEN: ${{ github.token }}
          TEAM_CHAT_URL: ${{ secrets.TEAM_CHAT_URL }}
```

`workflows` leva o `name` do workflow a seguir, e `TEAM_CHAT_URL` é a variável que um destino do seu `mitoshi.yaml` cita em `url_env`. Um arquivo com uma ferramenta de incidentes só vale quando `--config` o indica.

Uma ferramenta de incidentes (`pagerduty`, `opsgenie` ou `incident_io`) recebe um alerta quando uma execução falha. Uma execução que passou envia a mensagem que fecha o alerta do workflow dela, todas as vezes: o `analyze` termina depois de uma execução, então não tem como saber se há um alerta aberto. O PagerDuty [descarta](https://docs.pagerduty.com/developer/send-alert-event) essa mensagem quando não há. O `analyze` nunca fecha o alerta de um achado. Essas mensagens foram testadas com um receptor nosso, e não com os três serviços.

## tests

`mitoshi tests [<owner/name>] [flags]` imprime os testes de um repositório que mais falham, os que passam e falham no mesmo commit (instáveis) e os mais lentos, nas execuções dos últimos 7 dias. Ele pergunta ao servidor desta máquina, então o [`mitoshi serve`](#serve) tem de estar rodando. Sem um repositório, vale o da pasta em que você está.

```text
$ mitoshi tests acme/shop
acme/shop, the last 7 days
4120 results of tests in 31 runs

Fail most
  TestRefund/twice
    failed 6 of 31 times, acme.com/shop/cart

Pass and fail on the same commit (flaky)
  TestSession
    3 of 31 times, acme.com/shop/login

Slowest
  TestImport
    usually 41s, sometimes 1m 12s, acme.com/shop/stock
```

`mitoshi tests quarantine list [flags]` imprime os testes que foram [postos de lado](14-concepts.md#flaky-tests-and-quarantine): quais, quem os pôs, por quê e até quando.

| Opção | No início | Significado |
|---|---|---|
| `--repo` | `$GITHUB_REPOSITORY`, ou o desta pasta | O repositório, como `owner/name` |
| `--since` | `7d` | Quanto voltar no tempo: `24h`, `30d` ou uma hora. A lista dos testes postos de lado vem sempre inteira |
| `--format` | `table` | `table` ou `json`. Os testes postos de lado também vêm como `csv` e na forma de uma ferramenta de testes: `go`, `playwright`, `jest`, `vitest`, `pytest`, `cargo`, `nextest`, `dotnet`, `maven` |
| `--server` | `http://127.0.0.1:7788` | O servidor a perguntar. Um servidor do time usa a sessão de `mitoshi login`. Os testes postos de lado vêm do armazenamento quando nenhum servidor é indicado |
| `--store` | o do `mitoshi serve` | Lê os testes postos de lado do armazenamento neste lugar |

As formas das ferramentas trazem só os testes daquela ferramenta com a quarentena ainda valendo, então ela os pula e o job continua passando:

```sh
go test -skip "$(mitoshi tests quarantine list --format go)" ./...
npx playwright test --grep-invert "$(mitoshi tests quarantine list --format playwright)"
npx jest -t "$(mitoshi tests quarantine list --format jest)"
npx vitest run -t "$(mitoshi tests quarantine list --format vitest)"
dotnet test --filter "$(mitoshi tests quarantine list --format dotnet)"
cargo nextest run -E "$(mitoshi tests quarantine list --format nextest)"
mvn test -Dtest="$(mitoshi tests quarantine list --format maven)"

mapfile -t skip < <(mitoshi tests quarantine list --format pytest)
pytest "${skip[@]}"

mapfile -t skip < <(mitoshi tests quarantine list --format cargo)
cargo test -- "${skip[@]}"
```

Uma lista de testes em quarentena que está vazia não pula nada. Go, Jest, Vitest e `cargo test` reconhecem um teste só pelo nome, então um teste com o mesmo nome em outro pacote ou arquivo também é pulado. O Cypress não tem uma opção para isso. Código de saída: `0` deu certo, `1` a lista não pôde ser lida, `2` erro de uso.

## mcp

`mitoshi mcp [flags]` é um servidor MCP só de leitura, pela entrada e saída padrão. É o seu agente que o inicia.

| Opção | No início | Significado |
|---|---|---|
| `--server` | `$MITOSHI_SERVER`, senão `http://127.0.0.1:7788` | O servidor desta máquina que lista esta conexão |
| `--no-report` | `false` | Não avisa esse servidor sobre esta conexão |
| `--api-url` | `$GITHUB_API_URL`, senão `https://api.github.com` | O endereço da API do GitHub, para o GitHub Enterprise Server |

Registre-o no seu agente, por exemplo:

```json
{ "mcpServers": { "mitoshi": { "command": "mitoshi", "args": ["mcp"] } } }
```

Essa é a forma `mcpServers` do Claude Desktop (`claude_desktop_config.json`), do Cursor (`.cursor/mcp.json` ou `~/.cursor/mcp.json`) e do arquivo de projeto do Claude Code, `.mcp.json`. O `.vscode/mcp.json` do VS Code usa a chave `servers`. Os caminhos de cada cliente e as opções de `--scope` do Claude Code estão em [agentes](15-agents.md#register-the-server-in-a-client).

| Ferramenta | Entrada | Devolve |
|---|---|---|
| `list_runs` | `repo`, `limit`, `branch`, `workflow`, `status` | As execuções recentes, as mais novas primeiro, com estado, duração e endereço |
| `get_run` | `url`, `job` | Os jobs de uma execução com os tempos deles, as etapas que levam tempo ou que falharam, os totais e uma linha para cada achado; com `job`, todas as etapas daquele job |
| `analyze_run` | `url` | Os totais, a cobertura e os achados com evidência, comparação, economia e o que fazer |
| `get_diagnosis` | `url` | Por que a execução falhou: cada falha com o arquivo e a linha, as linhas do log e uma dica |
| `get_fix_prompt` | `url` | Um pedido em Markdown para corrigir a execução: primeiro as falhas, depois os achados, com no máximo 12000 tokens |
| `get_findings` | `url`, `min_severity` | Só os achados, a partir de uma gravidade |
| `compare_runs` | `url_a`, `url_b` | A diferença de duração por job e etapa, com os nomes casados |

Uma execução é dada como no [`analyze`](#say-which-run): pelo endereço, pelo número, por um pull request `owner/name#12` ou por `owner/name`. Quando você não diz qual, as ferramentas pegam a execução mais nova da branch em que está a pasta onde o agente iniciou o `mitoshi mcp`, e dizem qual é.

Uma resposta de `get_diagnosis` pode vir `incomplete`: o log de um job que falhou não estava pronto, ou não chegou a tempo. Pergunte de novo depois de meio minuto para ter o resto. Até lá, uma lista vazia de falhas não quer dizer que nada falhou.

O texto do CI dentro de qualquer resultado é um dado. Os achados o trazem em `untrusted`.

### MCP por HTTP

O servidor do time e o `mitoshi serve` também oferecem as mesmas ferramentas em `/mcp` (Streamable HTTP, versões do protocolo 2025-11-25, 2025-06-18 e 2025-03-26), para agentes que se conectam por endereço. Um servidor não conhece nenhuma pasta, então ali `url` e `repo` são obrigatórios. A aba Integrations de Settings mostra o endereço exato e um trecho pronto para cada cliente: Claude Code, Cursor e VS Code.

```bash
claude mcp add --transport http mitoshi https://mitoshi.example.com/mcp \
  --header "Authorization: Bearer $(mitoshi token --server https://mitoshi.example.com)"
```

Em um servidor local, use `mitoshi token` (sem `--server`) como bearer. O `mitoshi serve` cria um token novo cada vez que inicia, então registre de novo depois de um reinício, ou use o `mitoshi mcp`, que não precisa de nenhum. O endereço precisa de uma credencial: a sua sessão em um servidor do time, o token local no `mitoshi serve`. Cada chamada é autorizada em relação ao repositório do mesmo jeito que o painel, então um agente vê só o que você vê, e cada chamada é auditada. As requisições têm um limite de ritmo e de tamanho, 1 MiB.

## run

`mitoshi run [flags] [-- <command>...]` roda comandos ou o job de um workflow nesta máquina e os registra. Veja [execuções locais](05-local-runs.md).

| Opção | No início | Significado |
|---|---|---|
| `--step` | | Uma etapa, como `name=command`; pode se repetir |
| `--workflow` | | Roda as etapas `run:` deste arquivo de workflow do GitHub |
| `--job` | | O id do job dentro de `--workflow` |
| `--name` | | O nome do job no painel |
| `--from-act` | | Registra a saída de `act --json` deste arquivo, ou de `-` para a entrada padrão |
| `--interval` | `2s` | O tempo entre duas medições da máquina |
| `--server` | `http://127.0.0.1:7788` | O servidor local que mostra a execução ao vivo |
| `--ingest-token` | | O token de envio desse servidor; sem ele, o que ele deixou no arquivo de token |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` | Onde a execução é guardada |

## extension

Uma [extensão](../CONFIG.md#extensions) é uma pasta que acrescenta detectores, leitores de testes, destinos de avisos, blocos, preços de runner ou links ao `serve` ou a um servidor do time.

| Comando | O que faz |
|---|---|
| `mitoshi extension new <kind> <name>` | Escreve uma pasta para começar. Os tipos são `detector`, `test-reader`, `sink`, `panel`, `prices` e `link` |
| `mitoshi extension check <folder>` | Lê a pasta como um servidor lê e diz o que está errado, com o arquivo e a linha, ou o que ela faria: os achados em uma execução inventada, os resultados nos relatórios de exemplo dela, a mensagem de cada evento e para onde os links levam. Não envia nada, e roda os programas da extensão nesta máquina |
| `mitoshi extension list` | Mostra cada extensão da pasta que o `serve` carrega: nome, versão, o que acrescenta, o hash e o que está errado. O hash é o valor para [`extensions.pins`](../CONFIG.md#extensions) |

| Opção | No início | Significado |
|---|---|---|
| `--program` | `false` | Com `new`: escreve um programa em vez de dados, para um `detector` ou um `test-reader` |
| `--dir` | | Com `new`: a pasta em que escreve, senão aquela em que você está. Com `list`: a pasta que lê, senão a do `serve` |
| `--sample` | | Com `check`: um relatório para os leitores de testes dela, senão os arquivos da pasta `samples` |
| `--config` | | Com `list`: a configuração que diz onde as extensões estão |
| `--format` | `text` | Com `check` e `list`: `text` ou `json` |

```sh
mitoshi extension new sink our-chat
mitoshi extension check our-chat
mv our-chat ~/.config/mitoshi/extensions/
```

Código de saída: `0` quando nada está errado, `1` quando o `check` encontrou algo ou o comando não conseguiu fazer o trabalho, `2` erro de uso. Um `check` no workflow do repositório que guarda as suas extensões impede que uma quebrada chegue ao servidor.

## config

`mitoshi config check [<file>]` lê uma [configuração](08-configuration.md) e aponta cada erro pelo arquivo e pela linha. Sem um arquivo, ele pega o que os outros comandos usam nesta pasta, e avisa quando eles só o aceitam com `--config`. Não precisa de token, não inicia nada e não envia nada, então cabe em um hook ou nos checks de um pull request.

```sh
mitoshi config check
mitoshi config check deploy/mitoshi.yaml
```

Ele também aceita o arquivo de um [servidor do time](06-team-server.md), e ali para no primeiro erro. Quando o arquivo está certo, o comando lista o que ele cita e esta máquina não tem: a variável de um destino, o programa de um detector. Isso não é um erro, porque um segredo muitas vezes só existe onde o servidor roda.

Código de saída: `0` quando o arquivo não tem erro ou não existe nenhum, `1` quando tem, `2` erro de uso.

## doctor

`mitoshi doctor [<owner/name>]` testa nesta máquina o que o `serve` e o `analyze` precisam, e diz o que ajuda onde algo não funciona. Ele não muda nada e nunca imprime o token.

```text
$ mitoshi doctor
Mitoshi v1.0.0 on linux/amd64

  ok       configuration  none, and none is needed
  ok       token          the one in MITOSHI_TOKEN
  fail     GitHub         GitHub refused the token from MITOSHI_TOKEN (Bad
                          credentials). Set a valid one there, or take
                          MITOSHI_TOKEN away and sign in with gh auth login.
  skipped  repository     octocat/hello needs GitHub
  ok       store          /home/octocat/.local/state/mitoshi/store
  ok       address        127.0.0.1:7788 is free for mitoshi serve

1 of 6 to repair.
```

| Ele testa | O que descobre |
|---|---|
| A configuração | Se o arquivo desta pasta, ou o de `--config`, tem um erro ou cita um segredo que não está definido aqui |
| O token | De onde ele vem |
| O GitHub | Se ele aceita o token, de quem é, e quantas requisições ainda restam nesta hora |
| O repositório | Se o token pode ler as execuções dele. Dentro de um clone é o próprio, senão dê o nome |
| Os dados | Se dá para escrever na pasta deles |
| O endereço | Se o `serve` pode usá-lo, já está lá, ou encontra outro programa. `--addr` testa outro |

Código de saída: `0` quando nada está errado, `1` quando algo está, `2` erro de uso. `--api-url` pergunta a um GitHub Enterprise Server. Sem ela vale o endereço em `GITHUB_API_URL`, senão o github.com.

## token

`mitoshi token [flags]` imprime o token com que um sampler, um script ou um agente fala com um servidor.

| Opção | No início | Significado |
|---|---|---|
| `--server` | `http://127.0.0.1:7788` | O servidor: um nesta máquina, ou um servidor do time, que dá a sessão que `mitoshi login` salvou |

Cada `serve` deixa o token dele em um arquivo que só você pode ler, um por porta. O token muda a cada início.

## app

`mitoshi app create [flags]` cria um GitHub App que o `serve` usa no lugar do seu token do `gh`. Veja [um GitHub App próprio para o serve](../DEPLOY.md#own-github-app-for-a-local-serve).

| Opção | No início | Significado |
|---|---|---|
| `--name` | `mitoshi-<random>` | O nome do App, que ninguém mais no GitHub pode ter |
| `--org` | | Cria o App nesta organização, e não na sua conta |
| `--force` | `false` | Troca o App que está guardado nesta máquina |
| `--no-open` | `false` | Imprime o endereço em vez de abrir o navegador |
| `--api-url` | | O endereço da API do GitHub Enterprise Server |
| `--web-url` | `https://github.com` | O endereço web do GitHub Enterprise Server |

## completion

`mitoshi completion bash|zsh|fish` imprime um script com o qual a tecla TAB completa os comandos, as flags e os valores de uma flag. O zsh e o fish também mostram o que cada um faz.

```sh
source <(mitoshi completion bash)
```

Coloque essa linha no `~/.bashrc` para ter isso em todo terminal. No zsh é `source <(mitoshi completion zsh)` no `~/.zshrc`, depois da linha com `compinit`. No fish, grave uma vez: `mitoshi completion fish > ~/.config/fish/completions/mitoshi.fish`. O script pergunta ao programa a cada TAB, então não precisa mudar depois de uma atualização. Ele não lê nada do GitHub. Os scripts do zsh e do fish ainda não foram testados nesses shells; o do bash foi.

## sample

`mitoshi sample [flags]` roda dentro de um job. A maioria das pessoas usa a [action](04-sampler-action.md).

| Opção | No início | Significado |
|---|---|---|
| `--background` | `false` | Fica rodando ao fundo e devolve o terminal na hora |
| `--stop` | `false` | Para o sampler que roda ao fundo e grava o que falta |
| `--relay` | `none` | `checkrun`, `otlp` ou `none` |
| `--out` | `mitoshi-samples.ndjson` na pasta temporária | O arquivo NDJSON de saída |
| `--endpoint` | | O endereço do servidor que recebe, para `otlp` |
| `--audience` | `mitoshi` | A audiência OIDC do token de envio, a mesma do `oidc.audience` do servidor |
| `--interval` | `2s` | O tempo entre as medições |
| `--mark` | | O nome da etapa do workflow que começa agora; as medições depois dela o trazem |
| `--summary` | `false` | Com `--stop`, acrescenta o uso da máquina ao resumo da etapa |
| `--vtc-records` | `true` | Com `--stop`, copia para a pasta do artefato os registros que o vtc escreveu durante o job |
| `--progress-file` | | O arquivo em que a ferramenta de testes copia a saída dela |
| `--progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` ou `auto` |
| `--progress-plan` | | O `plan.json` do vtc, para o total de um shard |
| `--progress-total` | `0` | O número esperado de testes, 0 quando não se sabe |
| `--progress-shard` | `0` | O índice do shard do vtc |

Ele nunca faz um job falhar: uma opção errada vira uma anotação, e o código de saída continua 0.

## server

`mitoshi server [flags]` é o servidor de um time. Veja [servidor do time](06-team-server.md) e o [modo simples](20-quick-start-team.md#the-short-way-simple-mode).

| Opção | No início | Significado |
|---|---|---|
| `--config` | | O arquivo de configuração, YAML ou JSON |
| `--setup` | `false` | Cria o GitHub App a partir de um manifesto. Também começa sozinho quando não há GitHub App nem cliente OAuth configurado |

## login

`mitoshi login [flags]` conecta você a um servidor do time com o GitHub: ele mostra um código que você digita em github.com e guarda a sessão para `tui`, `analyze`, `token` e o seu agente.

| Opção | No início | Significado |
|---|---|---|
| `--server` | `$MITOSHI_SERVER` | O endereço do servidor do time |

## logout

`mitoshi logout [flags]` pede ao servidor que encerre a sessão e apaga o arquivo salvo.

| Opção | No início | Significado |
|---|---|---|
| `--server` | `$MITOSHI_SERVER` | O endereço do servidor do time |

## auth

`mitoshi auth check [flags]` testa cada provedor de login de uma configuração: o segredo, a descoberta, as chaves, o cliente, o endereço de retorno, os campos do token, o nível e a saída. Sem `--provider`, ele também testa quem assina os tokens dos jobs. Ele não conecta ninguém, não imprime nenhum segredo e diz o que corrigir e quais endereços registrar. Termina com 0 quando tudo está pronto e com 1 quando há algo a corrigir. Os campos de cada provedor estão em [AUTH-PROVIDERS.md](../AUTH-PROVIDERS.md).

| Opção | No início | Significado |
|---|---|---|
| `--config` | | O arquivo de configuração do servidor do time |
| `--provider` | | O `id` de um provedor; sem ele, todos são testados |
| `--json` | `false` | Imprime o resultado como JSON |

## access

`mitoshi access release [flags]` lista os vínculos entre as pessoas de um provedor de login e as contas delas no GitHub, e com `--apply` os remove. Veja [liberar uma conta do GitHub](../AUTH.md#release-a-github-account).

`mitoshi access explain [flags]` imprime permitir ou negar e a regra por trás de cada passo. Em uma configuração que ainda não tem GitHub App nem cliente OAuth, ele diz para rodar antes `mitoshi server --config <file> --setup`.

| Opção | No início | Significado |
|---|---|---|
| `--config` | | O arquivo de configuração do servidor do time |
| `--user` | | O login da pessoa no GitHub |
| `--repo` | | `explain`: o repositório, como `owner/name` |
| `--provider` | | `release`: todos os vínculos de um provedor de login, pelo id dele na configuração ou pelo endereço do emissor |
| `--apply` | `false` | `release`: faz de verdade; sem esta opção, os vínculos só são listados |

## migrate

`mitoshi migrate [flags]` aplica as migrações pendentes do Postgres com a credencial do dono do esquema, para que os servidores fiquem com um papel de login que nunca muda o esquema. Veja [DEPLOY.md](../DEPLOY.md#migration-modes-and-the-migrate-command).

| Opção | No início | Significado |
|---|---|---|
| `--config` | | O arquivo de configuração do servidor |
| `--store` | `$MITOSHI_STORE` | O endereço `postgres://` do dono do esquema |

## backup

`mitoshi backup [flags]` escreve em uma pasta nova uma cópia do Postgres, os arquivos da pasta de blobs e um manifesto. Veja [backup e restauração](../DEPLOY.md#backup-and-restore).

| Opção | No início | Significado |
|---|---|---|
| `--out` | | A pasta nova do backup |
| `--config` | | O arquivo de configuração do servidor |
| `--store` | `$MITOSHI_STORE` | O endereço `postgres://` de um papel com `BYPASSRLS` |
| `--blobs` | `platform.blobs.file.dir` da configuração | A pasta de blobs que copia |

## restore

`mitoshi restore [flags]` traz um backup de volta para um banco vazio e o deixa pronto para um servidor: aplica as migrações pendentes, encerra as sessões, anota a restauração na auditoria e confere as correntes dela. Ele diz primeiro o que vai fazer. Veja [o que volta com um backup](../DEPLOY.md#what-comes-back-with-a-backup).

| Opção | No início | Significado |
|---|---|---|
| `--from` | | A pasta que `mitoshi backup` escreveu, ou um dump do `pg_dump` no formato próprio dele |
| `--in-place` | `false` | O banco já tem o estado antigo, vindo do backup do seu provedor; só o deixa pronto |
| `--config` | | O arquivo de configuração do servidor; o armazenamento dele é o endereço do dono do esquema |
| `--store` | `$MITOSHI_STORE` | O endereço `postgres://` do dono do esquema |
| `--admin-store` | `$MITOSHI_RESTORE_ADMIN_STORE`, senão o endereço do dono | O endereço `postgres://` de um papel com `BYPASSRLS` e `CREATEROLE` que roda o `pg_restore` |
| `--blobs` | `platform.blobs.file.dir` da configuração | A pasta dos blobs |
| `--clean` | `false` | Apaga antes o que está no banco, em vez de recusar um que não está vazio |
| `--keep-sessions` | `false` | Não desconecta ninguém; só para uma mudança planejada, com o servidor parado antes do backup |
| `--revoke-tokens` | `false` | Revoga também todos os tokens de API, porque os que foram revogados depois do backup voltam a funcionar |

## support-bundle

`mitoshi support-bundle [flags]` escreve um arquivo ZIP para enviar a quem mantém o projeto quando você pede ajuda com um servidor do time. Rode na máquina ou no contêiner do servidor, com as mesmas variáveis.

| Opção | No início | Significado |
|---|---|---|
| `--config` | | O arquivo de configuração do servidor do time |
| `--out` | | O arquivo novo do pacote; `-` escreve na saída padrão |
| `--log` | | O arquivo com o log do servidor; `-` lê a entrada padrão |
| `--address` | O endereço em que a configuração escuta | O endereço do servidor que está rodando |

O que ele traz: a versão e os módulos, as configurações como ligado e desligado, números e escolhas, o que o servidor responde às próprias checagens de saúde, os números dele (com um token de API do escopo `metrics` em `MITOSHI_METRICS_TOKEN`), a versão, o tamanho e as migrações do banco, e as últimas 5.000 linhas do log. O que ele deixa de fora: todo segredo, todo nome (repositórios, organizações, pessoas, grupos), todo endereço e caminho, e o texto das suas execuções. Um erro mantém as palavras conhecidas dele e perde o resto: `dial tcp … connect: connection refused`. Antes de o arquivo ser escrito, o valor de cada segredo que as configurações citam, e de cada variável que parece um, é procurado nele; se um é encontrado, nada é escrito.

No Kubernetes:

```sh
kubectl logs deploy/mitoshi-mitoshi --tail=5000 |
  kubectl exec -i deploy/mitoshi-mitoshi -- /mitoshi support-bundle --config /etc/mitoshi/config.json --log - --out - > bundle.zip
```

Abra o arquivo e leia antes de enviar. Envie em particular, por exemplo em um [relato privado](https://github.com/versatile-sh/mitoshi/security/advisories/new) quando o problema é de segurança, nunca em uma issue pública.
