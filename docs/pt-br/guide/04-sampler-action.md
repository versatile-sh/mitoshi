# Adicionar o sampler

<!-- description: Coloque em um job um programa pequeno que mede a CPU, a memória e o disco de cada etapa, com as permissões de que ele precisa. -->

O sampler é um programa pequeno que roda ao lado das etapas de um job e mede a máquina: CPU, memória, disco, rede, os processos que mais usam e os testes que estão rodando. Sem ele, o Mitoshi mostra quanto tempo tudo levou. Com ele, você também vê o que a máquina estava fazendo.

Ele mede a cada 2 s, e mede a si mesmo também: a CPU e a memória que ele usou ficam no resumo do job, então você pode ler quanto ele custou. Quando o sampler tem um erro, ele mesmo assim termina com o código de saída 0, então a sua etapa não falha por causa dele.

## Adicione a um workflow

```yaml
permissions:
  contents: read
  actions: read

jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: versatile-sh/mitoshi/action@<commit-sha>
        with:
          setup-go: "true"
      - run: go test -json ./... | tee test.json
      - uses: versatile-sh/mitoshi/action@<commit-sha>
        if: always()
        with:
          command: stop
```

Inicie o sampler primeiro no job e encerre por último, com `if: always()`, para que ele também pare quando uma etapa falha. Escreva no seu workflow o SHA completo do commit da action, e não uma branch.

## O que ele mede

Ele lê os contadores do sistema (`/proc` no Linux, o mesmo tipo de dado no macOS e no Windows): CPU, memória, disco, rede, quanto tempo os processos tiveram de esperar por eles e os nomes dos processos com a memória de cada um. Ele nunca registra os argumentos de um processo nem as variáveis de ambiente. O que o próprio sampler usou é a linha `Sampler overhead` no resumo do job.

## Entradas

| Entrada | Padrão | Significado |
|---|---|---|
| `command` | `start` | `start` no começo do job, `stop` no fim, `mark` antes de uma etapa para dar nome a ela |
| `step` | | com `command: mark`, o nome exato da etapa que vem a seguir |
| `relay` | `none` | como as medições saem do job: `checkrun`, `otlp` ou `none` ([relays](#relays)) |
| `endpoint` | | endereço do seu servidor Mitoshi, para `otlp` |
| `interval` | `2s` | tempo entre duas medições |
| `progress-file` | | arquivo em que a sua ferramenta de testes escreve a saída |
| `progress-format` | `auto` | `gojson`, `vtc`, `junit`, `trx`, `jest`, `tap`, `libtest`, `specs` ou `auto` |
| `summary` | `true` | no `stop`, acrescenta ao resumo do job a tabela do que foi usado |
| `vtc-records` | `true` | no `stop`, acrescenta ao artefato, em `vtc/`, os registros do [vtc](26-vtc.md) escritos durante o job; `false` desliga |
| `artifact-suffix` | `<job>-<attempt>-<runner name>` | fim do nome do artefato, que precisa ser diferente para cada job. Uma matriz (um job iniciado várias vezes com valores diferentes) tem de montar esse nome com os valores dela |
| `audience` | `mitoshi` | para `otlp`, a quem o token do job se destina; igual a `oidc.audience` do servidor |
| `setup-go` | `false` | instala o Go antes, só quando `version` está vazia; um Go que o seu job prepara depois continua seguindo o próprio `go.mod` |
| `version` | | versão (`X.Y.Z`) da qual o sampler pronto é baixado; vazia, ele é compilado a partir do código |

Com `version` definida, a action baixa o programa dessa versão, compara o SHA-256 com `checksums.txt`, roda `gh attestation verify` quando o `gh` está instalado e guarda o programa em cache. Só quando isso falha ela compila a partir do código. Ainda não há versão publicada, então deixe `version` vazia por enquanto.

## Permissões

| Permissão | Para que serve |
|---|---|
| `actions: read` | encontrar o número do job onde a máquina não informa: GitHub Enterprise Server e runners próprios mais antigos |
| `checks: write` | só para o relay `checkrun`. Sem ela, o sampler avisa uma vez e fica com o artefato |
| `id-token: write` | só para o relay `otlp`, para o token com que o job prova quem ele é (OIDC) |

## Relays

Um relay é o caminho por onde as medições saem do job. Escolha um com a entrada `relay`:

| Relay | Como o Mitoshi recebe as medições |
|---|---|
| `none` | Depois do job. No `stop`, o job envia o artefato `mitoshi-samples-<suffix>`, que o GitHub guarda por 7 dias, e o Mitoshi lê esse artefato |
| `checkrun` | Enquanto o job roda, sem um servidor. O check run `mitoshi sampler · <job>` no GitHub é atualizado a cada 30 s com uma versão mais curta dos dados |
| `otlp` | Enquanto o job roda, direto para o seu [servidor do time](06-team-server.md). A cada 5 s um lote vai para `<endpoint>/api/ingest`, com o token OIDC do job |

## Andamento dos testes

O sampler também pode dizer quais testes estão rodando e quais já terminaram. Grave a saída da sua ferramenta de testes em um arquivo e dê o nome dele à action:

```yaml
- uses: versatile-sh/mitoshi/action@<commit-sha>
  with:
    progress-file: test.json
    progress-format: gojson
- run: go test -json ./... | tee test.json
```

### Comando de cada linguagem

O Mitoshi lê o que estas ferramentas já escrevem, sem plugin, a não ser onde a tabela diz o contrário. Aponte `progress-file` para o arquivo. `auto` reconhece o formato pelo conteúdo, nunca pelo nome do arquivo. Os mesmos arquivos são lidos dos [artefatos de relatório](14-concepts.md#test-ranking-from-junit-reports) depois da execução e preenchem a [aba Tests](27-end-to-end-tests.md#every-other-stack) dela.

| Linguagem | Comando | Formato |
|---|---|---|
| Go | `go test -json ./... \| tee test.json` | `gojson` |
| .NET / C# | `dotnet test --logger "trx;LogFileName=test.trx" --results-directory .` | `trx` |
| Java (Maven, Gradle) | O Surefire e o Gradle já escrevem JUnit XML (`target/surefire-reports/*.xml`, `build/test-results/test/*.xml`) | `junit` |
| Kotlin | o mesmo JUnit XML do Gradle ou do Maven | `junit` |
| Python | `pytest --junitxml=test.xml` | `junit` |
| JS e TS, Jest | `jest --json --outputFile=test.json` | `jest` |
| JS e TS, Vitest | `vitest run --reporter=json --outputFile=test.json` (ou `--reporter=junit`) | `jest` (ou `junit`) |
| JS e TS, Node | `node --test --test-reporter=tap \| tee test.tap` | `tap` |
| Rust, cargo-nextest | `cargo nextest run --profile ci` com um relatório JUnit em `.config/nextest.toml` | `junit` |
| Rust, libtest | `cargo test -- -Z unstable-options --format json \| tee test.jsonl` (nightly, ou `RUSTC_BOOTSTRAP=1`) | `libtest` |
| PHP | `phpunit --log-junit test.xml` | `junit` |
| Ruby | O RSpec não escreve JUnit sozinho: adicione a gem `rspec_junit_formatter` e rode `rspec --format RspecJunitFormatter --out test.xml` | `junit` |
| Swift | `swift test --xunit-output test.xml` | `junit` |
| Elixir | O ExUnit não escreve JUnit sozinho: adicione o pacote `junit_formatter` | `junit` |
| Dart | `dart test --reporter json` não é lido; converta para JUnit com uma ferramenta como `junitreport` | `junit` |
| Shell (bats), Perl (prove), Deno | `bats --tap`, `prove -v`, `deno test --reporter=tap` | `tap` |
| Testes de navegador: Playwright, Cypress, vtc | um arquivo de andamento com uma linha por spec: [testes de navegador](27-end-to-end-tests.md#while-the-suite-runs) | `specs` |

O que cada formato mostra:

| Formato | Quando é lido | Testes que rodam agora | Testes terminados e o texto de uma falha |
|---|---|---|---|
| `gojson`, `vtc` | linha por linha, enquanto os testes rodam | sim | sim |
| `libtest` | linha por linha, enquanto os testes rodam | sim | sim; o texto é o que o teste imprimiu |
| `tap` | linha por linha, enquanto os testes rodam | não, o TAP não diz quando um teste começa | sim; o texto é o bloco YAML do teste, que só é informado depois que esse bloco é lido |
| `junit`, `trx`, `jest` | uma vez, quando o arquivo está completo, e de novo quando ele muda | não | sim; o texto de uma falha vem só de `trx` e `jest` |
| `specs` | linha por linha, enquanto os testes rodam | os arquivos de spec | os testes de uma spec quando ela termina; o texto de uma falha vem com o relatório |

Um teste é reconhecido pela classe ou pelo arquivo e pelo nome: o `className` de um método de teste do TRX, o `classname` do JUnit, o arquivo do Jest e do Vitest, os nomes dos subtestes do TAP (`parent/child` como a suíte), o caminho do módulo do libtest (`mod::sub` como a suíte). Uma linha do TAP que só agrupa outros testes não é um teste: ela conta para o andamento e só é informada quando falha sem que nenhum dos filhos falhe. `# SKIP` e `# TODO` do TAP e `NotExecuted` e `Inconclusive` do TRX contam como pulados, `Timeout` e `Aborted` como erros.

### Dados de cada teste

Com esses formatos, o sampler também envia quais testes estão rodando agora e quais já terminaram. Ele faz isso a cada 2 s quando algo mudou, e a cada 10 s nos outros casos, em um lote JSON para `<endpoint>/api/ingest/tests`, com o mesmo token das medições.

| O que vai | Detalhe |
|---|---|
| Rodando agora | pacote, teste (com o subteste, `TestX/case`) e há quantos segundos ele roda. Um teste que espera por causa de `t.Parallel()` mostra `paused`, e o tempo dele fica parado |
| Terminado desde o último lote | pacote, teste, `pass`, `fail` ou `skip`, e quanto tempo levou. Uma linha sobre um pacote inteiro não tem nome de teste |
| Falhas | as últimas 40 linhas que o teste com falha imprimiu (ou o pacote, depois de um panic ou de um erro de build), cada uma com no máximo 400 bytes |

Um lote leva no máximo 200 testes em andamento, 500 resultados e 64 KiB de saída, e um job no máximo 20.000 resultados. Quando algo não cabe, os testes mais antigos que passaram saem primeiro e as falhas por último, e a página diz quantos ficaram de fora. Antes que a saída de uma falha deixe a máquina, os tokens, as senhas e as chaves que ela contém são apagados, como nos logs. Os nomes dos testes e todo o resto da saída chegam ao servidor como são, então não imprima um segredo em um teste.

Uma suíte de navegador conta arquivos de spec, e não testes. Cada lote dela também leva os totais até ali e os 100 testes mais novos que falharam ou são instáveis, então nada se perde quando um lote não chega, e a aba Tests da execução mostra tudo. Um servidor mais antigo não conhece `/api/ingest/tests` e responde 404: depois de cinco respostas assim, o sampler para de enviar os testes e continua com as medições. Um runner próprio, ou uma execução local que não consegue procurar o job no GitHub, pode definir `MITOSHI_JOB_ID`.

## Sem a action

O comando é `mitoshi sample`, com `--background` no começo e `--stop --summary` no fim. As opções dele estão em [CLI, TUI e MCP](10-cli-tui-mcp.md#sample).

Este também é o caminho para runners [sem acesso à internet](../DEPLOY.md#without-internet-access): ponha o programa na imagem deles, e nada precisa ser baixado.

```yaml
permissions:
  contents: read
  actions: read
  id-token: write

jobs:
  test:
    runs-on: [self-hosted]
    steps:
      - run: mitoshi sample --background --relay otlp --endpoint https://actions.example.org
        env:
          GITHUB_TOKEN: ${{ github.token }}
          MITOSHI_JOB_ID: ${{ job.check_run_id }}
      - run: make test
      - run: mitoshi sample --stop --summary
        if: always()
```
