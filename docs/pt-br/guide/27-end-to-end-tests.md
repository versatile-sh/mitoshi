# Resultados dos testes

<!-- description: Conecte os testes de qualquer linguagem, veja o que quebrou, o que uma mudança fez, o replay de um teste, o histórico e quantas máquinas bastam. -->

O Mitoshi lê os resultados dos seus testes nos artefatos que o seu workflow já envia, em qualquer linguagem. Os testes unitários e de integração de Go, pytest, Jest, Vitest, Java, .NET, Rust e [das outras](#every-other-stack) vêm do relatório que a ferramenta escreve. O Playwright e o Cypress trazem também as novas tentativas, as etapas, as capturas de tela, os vídeos e os traces de cada teste. Uma execução diz o que quebrou e se isso é novo, um pull request diz o que a mudança fez com os testes, e cada teste tem o seu histórico ao longo das execuções. Nada é gravado por terceiros, e nenhuma chave é necessária. Os dados ficam nos artefatos do GitHub; o Mitoshi abre um deles quando alguém pede.

O Mitoshi é um projeto independente. Não é afiliado, endossado nem patrocinado pela Cypress.io, Inc. ou pela Microsoft; "Cypress" e "Playwright" são os nomes das ferramentas de onde vêm os dados.

## Playwright

Use o reporter blob no CI. É o único relatório que traz juntos o número do shard (a parte da suíte que coube a cada máquina), o status da execução e os anexos.

```ts
// playwright.config.ts
import { env } from 'node:process'
import { defineConfig } from '@playwright/test'

export default defineConfig({
  retries: env.CI ? 2 : 0,
  reporter: env.CI ? [['blob'], ['line']] : 'list',
  use: { screenshot: 'only-on-failure', video: 'retain-on-failure', trace: 'retain-on-failure' },
})
```

```yaml
strategy:
  fail-fast: false
  matrix:
    shard: [1, 2, 3]
steps:
  - uses: actions/checkout@v4
  - run: npx playwright test --shard=${{ matrix.shard }}/3
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: blob-report-${{ matrix.shard }}
      path: blob-report
      retention-days: 14
```

Envie com `!cancelled()`, e não só quando dá certo, senão o shard que falha não deixa relatório. Um shard que não deixa nenhum aparece como faltando, nunca como uma execução completa. Você não precisa de um job para juntar os relatórios: o Mitoshi junta os shards sozinho.

Se o [vtc](26-vtc.md) divide a suíte, envie a pasta de registro inteira de cada shard (`.vtc/playwright/<i>`) em um artefato com `playwright` no nome: o relatório de dentro não diz qual é o shard, mas o `record.json` ao lado diz.

## Cypress

Se o [vtc](26-vtc.md) roda a suíte, envie a pasta de registro de cada shard (`.vtc/spec/<i>`) em um artefato com `cypress` no nome e não acrescente mais nada: o Mitoshi lê o `results.json` dela, que também diz o shard, então um shard que falta é avisado.

O próprio Cypress não escreve nenhum arquivo que guarde as novas tentativas de um teste. Sem o vtc, acrescente isto à configuração: ela escreve um arquivo JSON pequeno por spec a partir do evento documentado `after:spec`, sem nenhum pacote para instalar, e o arquivo de andamento que deixa você [acompanhar a suíte enquanto ela roda](#while-the-suite-runs).

```js
// cypress.config.js
const { defineConfig } = require('cypress')
const { createHash } = require('node:crypto')
const { appendFileSync, existsSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs')
const { join } = require('node:path')
const { env, pid } = require('node:process')

let launched = {}

function writeProgress(line) {
  appendFileSync('cypress-progress.ndjson', JSON.stringify({ ...line, at: new Date() }) + '\n')
}

function outcomeOf({ state, attempts }) {
  const states = (attempts || []).map((a) => a.state)
  if (states.includes('failed') && states.includes('passed')) return 'flaky'
  return { pending: 'skipped', skipped: 'not_run' }[state] || state
}

function fileOf(ending, ...parts) {
  const id = createHash('sha256').update(parts.join('\0')).digest('hex').slice(0, 16)
  mkdirSync('cypress/results', { recursive: true })
  return join('cypress/results', [env.GITHUB_RUN_ATTEMPT || 1, env.SHARD || 0, pid, id].join('-') + ending)
}

function replayOf(spec, title, retry) {
  return fileOf('.replay.ndjson', spec, ...title, retry)
}

function keepReplay({ spec, title, retry, from, text, last }) {
  const source = last && existsSync(spec) && { type: 'source', file: spec, text: readFileSync(spec, 'utf8') }
  writeFileSync(replayOf(spec, title, retry), source ? text + JSON.stringify(source) + '\n' : text, { flag: from ? 'a' : 'w' })
  return null
}

function attemptOf(spec, title, { state }, retry) {
  const replay = replayOf(spec, title, retry)
  return existsSync(replay) ? { state, replay } : { state }
}

function writeResults(spec, results) {
  if (!results || !results.stats) return
  const { startedAt, endedAt, failures } = results.stats
  const tests = results.tests || []
  writeFileSync(fileOf('.json', spec.relative), JSON.stringify({
    schema: 'mitoshi.cypress/1',
    cypress: launched.cypressVersion,
    browser: launched.browser && launched.browser.name,
    spec: spec.relative,
    started_at: startedAt,
    ended_at: endedAt,
    tests: tests.map((t) => ({
      title: t.title,
      state: t.state,
      duration_ms: t.duration,
      error: t.displayError || '',
      attempts: (t.attempts || []).map((a, retry) => attemptOf(spec.relative, t.title, a, retry)),
    })),
    screenshots: (results.screenshots || []).map((s) => ({ path: s.path })),
    video: results.video || '',
    error: results.error || '',
  }))
  writeProgress({
    type: 'spec',
    spec: spec.relative,
    status: failures || results.error ? 'failed' : 'passed',
    duration_ms: new Date(endedAt) - new Date(startedAt),
    tests: tests.map((t) => ({
      title: t.title,
      status: outcomeOf(t),
      duration_ms: t.duration,
      retries: Math.max((t.attempts || []).length - 1, 0),
    })),
  })
}

module.exports = defineConfig({
  retries: { runMode: 2, openMode: 0 },
  video: true,
  e2e: {
    setupNodeEvents(on) {
      on('before:run', (details) => {
        launched = details || {}
        writeProgress({
          schema: 'mitoshi.spec.progress/1',
          type: 'start',
          runner: 'cypress',
          shard: Number(env.SHARD) || undefined,
          shards: Number(env.SHARDS) || undefined,
          specs: launched.specs && launched.specs.length,
        })
      })
      on('before:spec', (spec) => {
        writeProgress({ type: 'spec', spec: spec.relative, status: 'running' })
      })
      on('after:spec', writeResults)
      on('task', { 'mitoshi:replay': keepReplay })
      on('after:run', (results) => {
        writeProgress({ type: 'end', status: results && results.totalFailed === 0 ? 'passed' : 'failed' })
      })
    },
  },
})
```

```yaml
  - run: npx cypress run
    env:
      SHARD: ${{ matrix.shard }}
      SHARDS: 3
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: cypress-${{ matrix.shard }}
      path: |
        cypress/results
        cypress/screenshots
        cypress/videos
```

- **Os seus próprios handlers.** Antes do Cypress 16.3.0, um segundo handler do mesmo evento, como `on('after:spec')`, substitui o primeiro. Se você já tem um, chame `writeResults(spec, results)` ou `writeProgress` a partir dele, em vez de acrescentar outro.
- **A sua própria divisão.** `SHARD` e `SHARDS` dizem qual parte das specs esta máquina roda e quantas partes existem; o Cypress não divide sozinho. Elas só servem à [visão ao vivo](#while-the-suite-runs), que assim também cita as máquinas de que não teve notícia. Deixe as duas de fora quando toda máquina roda todas as specs.
- Os arquivos nunca trazem o `config` do Cypress nem o valor de uma variável de ambiente. Não acrescente isso: eles podem conter segredos.
- Vários comandos `cypress run` em uma máquina: defina `trashAssetsBeforeRuns: false`, senão cada um apaga as capturas de tela e os vídeos do anterior.
- Um arquivo de spec que não compila não tem testes, então aparece como um teste que falhou, com o nome do arquivo, o erro do compilador e sem duração.
- O que o Cypress não informa continua "not available": o erro e a duração de cada tentativa, as etapas e o worker. A execução guarda o estado de cada tentativa, então os testes instáveis são exatos.

### Comparar capturas de tela no Cypress

O Cypress só compara capturas de tela com um plugin, e cada plugin escreve as imagens em uma pasta própria. Envie essa pasta junto com os resultados: o teste que falhou mostra então as imagens lado a lado, uma sobre a outra com um controle deslizante, ou como a diferença.

| Plugin | Versões | Pasta para enviar |
| --- | --- | --- |
| `@simonsmith/cypress-image-snapshot` | 9 a 11 | `cypress/snapshots` |
| `cypress-image-snapshot` | 3, 4 | `cypress/snapshots` |
| `cypress-visual-regression` | 5, 6 | `cypress/snapshots` |
| `cypress-image-diff-js` | 2 | `cypress-image-diff-screenshots` |
| `cypress-image-diff-js` | 1 | `cypress-visual-screenshots` |
| `@frsource/cypress-plugin-visual-regression-diff` | 3, 4 | `cypress/e2e/**/__image_snapshots__` |
| `@pixsame/cypress-plugin-visual-regression-diff` | 1 | `cypress/e2e/**/__image_snapshots__` |

```yaml
      path: |
        cypress/results
        cypress/screenshots
        cypress/videos
        cypress/snapshots
```

- **Envie a pasta inteira**, com as imagens de referência que já estão no seu repositório. O Mitoshi lê os artefatos da execução e mais nada; sem a referência, ele mostra as outras imagens e diz qual falta. Quando um teste visual falhou e nenhuma das imagens dele chegou, a página dele diz qual pasta acrescentar.
- **Como uma imagem encontra o teste dela.** Os plugins não escrevem relatório, então o Mitoshi segue a pasta do arquivo de spec e o nome da imagem: o título do teste, ou o nome que você dá ao comando, quando o erro do teste o traz. Quando dois testes de um arquivo podem ter feito a mesma imagem, ele não escolhe. Os dois a mostram e dizem que o relatório não informa de qual deles ela é.
- **Um arquivo com três imagens.** Os dois plugins `image-snapshot` põem a referência, a diferença e a imagem nova em um arquivo só. O Mitoshi o recorta, também com `diffDirection: 'vertical'`. Com `onlyDiff: true`, o arquivo tem só a diferença; a imagem nova falta, e a página diz isso.
- **Várias tentativas.** O `cypress-visual-regression` guarda as imagens de cada tentativa. Os outros as escrevem de novo a cada vez, então elas ficam com a última tentativa que falhou.
- **Pastas e nomes seus.** As pastas acima são as do início. Outro lugar também funciona, desde que as últimas pastas mantenham os nomes, como `base`, `actual` e `diff`; um modelo que muda os nomes dos arquivos não funciona.

Esses plugins são feitos e mantidos por outras pessoas. O Mitoshi lê os arquivos que eles escrevem e não distribui nada deles.

### Gravar as etapas de um teste do Cypress

Uma captura de tela mostra como um teste terminou. Uma gravação deixa você [percorrer o teste etapa por etapa](#replay-a-test): a página antes e depois de cada comando, o console, a rede e o código. A configuração acima já guarda o que os testes enviam; faltam duas coisas.

1. Salve o gravador do seu Mitoshi, `https://mitoshi.example.com/replay/mitoshi-replay.js`, como `cypress/support/mitoshi-replay.js`. É um arquivo legível que não precisa de nenhum pacote.
2. Inicie o gravador no arquivo de suporte:

```js
// cypress/support/e2e.js
import './mitoshi-replay.js'

globalThis.MitoshiReplay.cypress({ mask: ['[data-private]'] })
```

- **O que é gravado.** Cada tentativa que falhou, e todas as tentativas de um teste que rodou de novo. `keep: 'all'` grava também os testes que passaram. Nada é escrito com `cypress open`, a não ser que você defina `interactive: true`.
- **Para onde vai.** Um arquivo por tentativa, ao lado dos resultados, com no máximo 8 MB; `limits: { total: 4_000_000 }` diminui isso. Quando uma tentativa tem mais, as etapas e a página da falha ficam, outras páginas do fim ficam de fora, e o replay diz isso.
- **O que nunca é escrito.** Senhas, códigos de uso único e campos de cartão, os valores de parâmetros como `token` ou `secret` em um endereço, cabeçalhos, cookies, storage e os corpos das requisições. O resto você indica em `mask`, uma lista de seletores: o texto e os valores dentro deles viram pontos antes de qualquer coisa sair da página. Um comando com `{ log: false }` não é gravado, e o que ele digita fica escondido.
- **O que falta em uma gravação.** Páginas de outra origem (`cy.origin`), o console e a rede de um frame interno, mensagens de WebSocket e os estilos de uma folha de outra origem, a não ser que o `<link>` dela tenha `crossorigin`.
- O gravador usa só eventos documentados do Cypress, não pede nada à rede e não muda o resultado de um teste.

## Todas as outras linguagens

Os testes unitários e de integração de qualquer linguagem têm as mesmas páginas. Escreva um relatório com o que a ferramenta já tem, envie e dê ao artefato um nome com `test-results` ou `junit`:

| Linguagem | Comando | O que o relatório diz |
| --- | --- | --- |
| Go | `go test -json ./... > test.json` | Os pacotes com os tempos, os subtestes, as novas tentativas do gotestsum, os builds que falharam |
| pytest | `pytest --junitxml=junit.xml` | Os arquivos, as classes e os parâmetros, a mensagem da asserção |
| Jest | `jest --json --outputFile=test-results.json` | Os arquivos, os títulos em níveis, os arquivos que não puderam ser carregados |
| Vitest | `vitest run --reporter=json --outputFile=test-results.json` | O mesmo que o Jest |
| Node.js | `node --test --test-reporter=junit --test-reporter-destination=junit.xml` | Os títulos em níveis, o lugar da falha |
| Java, Kotlin, Scala | O Gradle e o Maven escrevem `TEST-*.xml` sozinhos | As classes, as novas tentativas do Surefire |
| .NET | `dotnet test --logger trx` | As classes, as categorias como tags, o início e o fim de cada teste |
| Rust | `cargo nextest run --profile ci` com um relatório JUnit, ou as linhas JSON do libtest | Os crates e os binários, as novas tentativas do nextest |
| RSpec | `rspec --format RspecJunitFormatter --out junit.xml` | Os arquivos e as descrições completas |
| WebdriverIO | o reporter `junit` dele | As specs, com o navegador como projeto |
| PHPUnit, Swift, ExUnit, GoogleTest | o arquivo JUnit deles | As classes, os módulos ou as suítes |
| Bats, prove, Deno e outros | TAP | Os testes e os grupos |

```yaml
  - run: go test -json ./... > test.json
  - uses: actions/upload-artifact@v4
    if: ${{ !cancelled() }}
    with:
      name: test-results-${{ matrix.os }}
      path: test.json
```

- **Um shard do [vtc](26-vtc.md)** em qualquer uma dessas linguagens é lido da pasta de registro dele: envie `.vtc/spec/<i>` ou `.vtc/shards/<i>` inteira. O registro dentro dela diz qual é o shard, então um que não deixou nada é avisado. Os nomes de artefato que ele usa no início, como `test-shard-0`, precisam de um padrão próprio em [`tests.artifact_globs`](../CONFIG.md#tests): `"*shard*"`.
- **Os mesmos testes em dois formatos** contam uma vez, e vale o relatório que diz mais. Envie os dois quando precisar dos dois.
- **O que um formato não informa** aparece como não disponível, nunca como zero. Um arquivo JUnit simples não tem tentativas, então não distingue um teste instável de um que passou; rode de novo os testes que falharam com a própria ferramenta (`--rerun-fails` do gotestsum, `rerunFailingTestsCount` do Surefire, `retries` do nextest) e o relatório traz as duas tentativas.
- **A página usa as palavras da ferramenta**: pacotes em Go, classes em Java e .NET, arquivos no pytest e no Jest, specs só onde a ferramenta tem specs.
- **Uma execução com várias ferramentas** abre com todas juntas, com a ferramenta ao lado de cada teste. O seletor acima dos números mostra uma só.
- **Uma execução com dezenas de milhares de testes** abre com os 5.000 que dizem mais, as falhas primeiro. Os números contam todos, os filtros da visão Tests procuram em todos, e o CSV tem cada um.

## Só JUnit

Um arquivo JUnit do Playwright ou do Cypress funciona, com menos coisa dentro. Ele não tem novas tentativas, então o Mitoshi diz que a instabilidade **não está disponível**, em vez de mostrar zero, e não há etapas nem tentativas. Dê ao artefato um nome com `junit`. O arquivo JUnit do Cypress traz o título completo como um texto só, então um teste lido dele não é a mesma linha que o teste lido do arquivo acima: mude de formato uma vez, e não para lá e para cá.

Se uma execução tem vários formatos de uma suíte de navegador, cada teste conta uma vez e vale o mais completo: blob do Playwright, JSON do Playwright, resultados do Cypress, JUnit. Um arquivo JUnit ao lado de um relatório mais completo não tira nada dele. Um teste que só o arquivo JUnit tem também conta, e o Mitoshi diz quantos são.

## Enquanto a suíte roda

O relatório de uma máquina chega quando o job dela o envia, no fim. Para ver cada spec assim que termina, e um teste que falhou assim que a spec dele termina, deixe o [sampler](04-sampler-action.md) acompanhar a suíte: inicie-o no começo do job com um relay (o caminho por onde as medições saem do job) e o arquivo de andamento da suíte.

```yaml
permissions:
  contents: read
  actions: read
  id-token: write
steps:
  - uses: actions/checkout@v4
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://mitoshi.example.com
      progress-file: playwright-progress.ndjson
      setup-go: "true"
  - run: npx playwright test --shard=${{ matrix.shard }}/3
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
      artifact-suffix: e2e-${{ matrix.shard }}
```

| Quem roda a suíte | `progress-file` |
| --- | --- |
| Playwright, com o reporter abaixo | `playwright-progress.ndjson` |
| Cypress, com a configuração acima | `cypress-progress.ndjson` |
| [vtc](26-vtc.md) (`vtc spec test --shard <i>`), sem acrescentar nada | `.vtc/spec/<i>/progress.ndjson`, ou seja, `.vtc/spec/${{ matrix.shard }}/progress.ndjson` em uma matriz; o vtc conta `<i>` a partir de 0 |

O caminho começa na raiz do checkout, então uma suíte que roda em `web` escreve `web/playwright-progress.ndjson`. O arquivo pode aparecer depois do sampler. Continue enviando o relatório: só ele tem o erro, as etapas e as capturas de tela de um teste.

No Playwright, salve este reporter ao lado da configuração e acrescente-o à lista, `[['blob'], ['line'], ['./mitoshi-progress.mjs']]`. Ele usa só os eventos documentados de reporter e não instala nenhum pacote.

```js
// mitoshi-progress.mjs
import { appendFileSync } from 'node:fs'

const outcomes = { expected: 'passed', unexpected: 'failed', flaky: 'flaky', skipped: 'skipped' }

const write = (line) =>
  appendFileSync('playwright-progress.ndjson', JSON.stringify({ ...line, at: new Date() }) + '\n')

const fileOf = (test) => test.titlePath()[2]

const resultOf = (test) => {
  const [, project, , ...title] = test.titlePath()
  const asExpected = test.results.some((r) => r.status === test.expectedStatus)
  return {
    title,
    project,
    status: test.outcome() === 'skipped' && !asExpected ? 'not_run' : outcomes[test.outcome()],
    duration_ms: test.results.reduce((sum, r) => sum + r.duration, 0),
    retries: Math.max(test.results.length - 1, 0),
  }
}

export default class MitoshiProgress {
  specs = new Map()

  printsToStdio() {
    return false
  }

  onBegin(config, suite) {
    for (const test of suite.allTests()) {
      const spec = this.specs.get(fileOf(test)) ?? { tests: [], left: new Set() }
      spec.tests.push(test)
      spec.left.add(test)
      this.specs.set(fileOf(test), spec)
    }
    write({
      schema: 'mitoshi.spec.progress/1',
      type: 'start',
      runner: 'playwright',
      shard: config.shard?.current,
      shards: config.shard?.total,
      specs: this.specs.size,
    })
  }

  onTestBegin(test) {
    const spec = this.specs.get(fileOf(test))
    if (spec.began) return
    spec.began = Date.now()
    write({ type: 'spec', spec: fileOf(test), status: 'running' })
  }

  onTestEnd(test, result) {
    const runsAgain = result.status !== test.expectedStatus && result.retry < test.retries
    const { left } = this.specs.get(fileOf(test))
    if (!runsAgain) left.delete(test)
    if (left.size === 0) this.ended(fileOf(test))
  }

  onEnd(result) {
    for (const [file, { left }] of this.specs) if (left.size > 0) this.ended(file)
    write({ type: 'end', status: result.status === 'passed' ? 'passed' : 'failed' })
  }

  ended(file) {
    const { tests, began } = this.specs.get(file)
    const results = tests.map(resultOf)
    const some = (status) => results.some((t) => t.status === status)
    write({
      type: 'spec',
      spec: file,
      status: some('failed') ? 'failed' : some('not_run') ? 'not_run' : 'passed',
      duration_ms: began && Date.now() - began,
      tests: results,
    })
  }
}
```

O que a aba Tests da execução mostra então:

- **Cada máquina**: as specs que terminaram entre as que ela recebeu, a spec que ela roda agora e desde quando. Uma máquina que parou de enviar diz quando deu notícia pela última vez, e um shard de que ainda não se teve notícia também tem a sua linha.
- **Cada spec que terminou**, a mais nova primeiro, com os testes que falharam e os instáveis abaixo dela. Um teste se abre quando o relatório da máquina dele chega.
- **Os totais até agora.** Eles nunca são finais. O relatório de uma máquina toma o lugar do que chegou ao vivo, então um teste conta uma vez, e quando a execução termina a aba mostra o relatório normal. Uma execução que terminou sem relatório mantém o que chegou ao vivo, e diz isso. Um `mitoshi serve` local só lê o GitHub quando você pede: os resultados ao vivo chegam sozinhos ali também, mas os relatórios e o fim da execução esperam por uma atualização ou pelo intervalo de atualização que você escolher.
- **Suítes longas.** A lista mostra as 100 linhas mais novas, e um botão acrescenta mais, até 500. O relatório tem todos os resultados.
- **Nenhuma spec em andamento.** Algumas ferramentas recebem todas as specs em um processo só e contam os resultados juntos no fim. A máquina diz então quantas specs tem e que elas podem chegar todas de uma vez.
- **Uma nova tentativa dos jobs que falharam** começa os próprios resultados ao vivo. Uma máquina que não roda de novo mantém a linha dela, com os resultados e o número da tentativa de que eles vêm. Uma spec que o vtc aproveitou de uma tentativa anterior conta como pronta, sem tempo.

Os resultados ao vivo têm nomes, desfechos e tempos, nunca o texto de um erro. Eles precisam de `read_samples`, como os outros testes ao vivo de um job, e não são guardados: o relatório os tem. Com `relay: checkrun`, eles chegam a cada 30 segundos, mais ou menos, e o runner não precisa alcançar nenhum servidor. Outra ferramenta também pode escrever o arquivo: o [contrato](../../CONTRACT.md#progress-file-of-a-browser-suite) descreve as linhas dele.

## Shards e matrizes

O Mitoshi junta os relatórios de todas as máquinas da execução.

- **Um shard que falta.** Com `--shard`, cada número de shard tem de ser informado tantas vezes quanto os outros. Se uma matriz roda três shards em dois navegadores e um job não deixa relatório, aquele shard aparece como faltando, mesmo que o outro navegador o tenha informado. Uma máquina que não deixa nenhum dos shards dela não pode ser notada: nada na execução diz o nome dela.
- **Um teste em várias máquinas**, como o mesmo projeto em Linux, macOS e Windows, é uma linha só: vale o pior resultado, e a duração é a da máquina mais lenta. O mesmo teste em dois navegadores são duas linhas.
- **A linha do tempo** tem uma faixa por worker de cada máquina, com o nome do artefato de onde veio o relatório. Dê a cada job da matriz um nome de artefato próprio, por exemplo `blob-report-${{ matrix.project }}-${{ matrix.shard }}`. Quando um artefato traz os relatórios de várias máquinas, a pasta ou o arquivo dentro dele é acrescentado ao nome.

## Uma execução com várias tentativas

Depois de "Re-run failed jobs", o GitHub mostra como parte da nova tentativa os jobs que não rodaram de novo, e a aba Tests dessa tentativa mostra os resultados deles também: ela tem a suíte inteira, e não só os shards que rodaram de novo. Uma linha acima dos resultados diz quantos testes são de uma tentativa anterior e quais shards não têm relatório mais novo, e cada um desses testes e arquivos de spec cita a tentativa dele. Quando o job de um shard rodou de novo e não deixou relatório, o relatório antigo não toma o lugar dele, e a página diz isso. "Re-run all jobs" apaga os artefatos das tentativas anteriores, então as páginas delas ficam só com o que o Mitoshi guardou.

Quando o vtc roda um shard de novo com `--earlier`, ele roda só as specs que falharam e mantém os resultados das outras. A página dessa tentativa mostra o shard inteiro e diz, de cada resultado mantido, de qual tentativa ele é. O início e a duração da execução são os do que rodou de novo, e a linha do tempo desenha o trabalho de uma tentativa anterior em faixas próprias, a partir do início daquela tentativa.

As listas, as taxas, as ordens e os históricos contam cada resultado uma vez, na tentativa que o rodou. A lista de execuções mostra uma nova tentativa com os testes que ela rodou e diz quantos resultados são de antes.

## Quais artefatos são lidos

Os artefatos cujo nome combina com [`tests.artifact_globs`](../CONFIG.md#tests): no início, um nome com `junit`, `test-results`, `playwright`, `blob-report` ou `cypress`. Quando uma execução tem artefatos e nenhum nome combina, a aba Tests dela cita alguns e dá as linhas para acrescentar. Um artefato enviado com `archive: false` também funciona; o GitHub dá a ele o nome do arquivo, então escolha um que combine, por exemplo com `PLAYWRIGHT_BLOB_OUTPUT_NAME: blob-report-1.zip`. O Mitoshi pede ao GitHub faixas de bytes, então um artefato grande não é baixado inteiro para ler um relatório dentro dele; quando o armazenamento não aceita faixas, ele é baixado uma vez, até 1 GiB. Tudo o que ficou de fora (grande demais, expirado, feito por outra tentativa, de uma versão desconhecida, um shard que falta) aparece na lista junto com os resultados.

Uma execução concluída é lida uma vez em segundo plano e guardada, abra alguém ou não, então os resultados dela continuam depois que o artefato expira. Um `mitoshi serve` local lê quando alguém pede, se você não muda nada, e ali uma execução é guardada quando é aberta; `--sync background` guarda todas. Depois de uma pausa ou de um reinício, só as execuções mais novas das últimas seis horas são recuperadas; uma mais antiga não gera aviso nem exportação, e os testes dela são guardados quando alguém a abre. Nada é lido enquanto o orçamento do GitHub está baixo ([quanto custa uma execução](../CONFIG.md#a-completed-run)). A mídia não é guardada: uma captura de tela, um vídeo ou um trace se abre até o GitHub apagar o artefato.

Um teste só tem imagens quando a ferramenta as salvou, e as listas marcam cada teste que tem. As duas ferramentas as salvam em uma falha com a configuração acima. As imagens que uma checagem visual compara vêm com o relatório blob do Playwright; o Cypress precisa da [pasta do plugin dele](#compare-screenshots-in-cypress). Para ter também as dos testes que passam, defina `screenshot: 'on'` no Playwright ou chame `cy.screenshot()` no Cypress; o artefato cresce com cada imagem.

## Como ler os resultados

| Palavra | Significado |
| --- | --- |
| Failed (falhou) | A última tentativa não terminou como o teste espera. Um teste marcado para falhar que falhou conta como passou |
| Flaky (instável) | Falhou e depois passou na mesma execução. O mesmo teste em dois shards ou em dois navegadores nunca é instável por isso |
| Mixed (misto) | Falhou e passou em execuções, ou tentativas, diferentes do mesmo commit. É um sinal separado de instável |
| Not run (não rodou) | Estava planejado e nunca foi executado, por exemplo porque um hook falhou ou a execução parou. Não é o mesmo que pulado. Um arquivo de spec que um shard nunca começou, porque o vtc parou depois de `max-failures`, aparece como não rodou, com esse motivo; os testes dele não são conhecidos, então não entram em nenhum total |
| New, Known, Not on main (novo, conhecido, não existe na main) | O resultado anterior mais novo deste teste na branch de base, aqui `main`, passou, falhou ou não existe. Enquanto essa branch não tem nenhum resultado, uma falha não tem nenhum dos três |
| Broken (quebrado) | Pelo menos as duas últimas execuções na branch de base falharam, depois de uma que passou |
| Quarantined (em quarentena) | Falhou, e alguém o tirou do veredito: a falha é mostrada e contada e não deixa nada vermelho. **Quarantine ended** marca um teste cujo último dia passou, então a falha dele volta a contar |

Um teste pode falhar enquanto o job dele passa, por exemplo com `continue-on-error`. A aba Failures de uma execução assim diz que nenhum job falhou e lista os testes que falharam, com um link para as causas.

Um [destino de avisos](21-alerting.md#tests-that-broke) pode contar ao seu time quando um teste fica quebrado, ou quando a taxa de instabilidade da branch padrão passa de um número que você escolhe.

As falhas com a mesma causa ficam juntas. O texto comparado é a primeira linha do erro e aquilo de que ele fala: o localizador, o valor esperado, o nome da imagem ou o que o teste estava esperando. A comparação ignora o que muda de uma execução para outra: números longos, horários, endereços, ids gerados, o valor recebido e quantos pixels diferem. O erro que só diz que o tempo do teste acabou cede o lugar ao que vem depois, que diz em quê.

Dois limites para conhecer. Uma asserção que não dá nome a nada, como `expect(received).toBe(expected)`, é agrupada pelo arquivo em que está, então duas delas em um arquivo, com o mesmo valor esperado, formam um grupo só; uma mensagem sua (`expect(total, 'cart total').toBe(3)`) as separa. E uma palavra curta e aleatória dentro de um localizador ou de uma mensagem parece um nome, então cada valor forma um grupo próprio.

Uma ordem de testes ou de arquivos de spec lê as 200 execuções mais novas de cada repositório no intervalo de tempo. Ela para antes depois de 200000 resultados, que uma suíte de 2000 testes tem em 100 execuções, ou depois de 8 MB de nomes de teste diferentes; os de uma suíte normal ocupam menos de 1 MB. A página diz então que as execuções mais antigas ficaram de fora e conta só as que leu. Novo, conhecido e desconhecido se comparam com as 50 execuções mais novas da branch de base: a branch para onde vai o pull request ou, em uma execução sem pull request, a branch padrão.

A lista de execuções, os números acima das listas e os erros leem mais: as 5000 tentativas de execução mais novas de cada repositório. Os erros param antes depois de 8 MB de textos de erro e nomes de teste diferentes. De uma execução, o Mitoshi guarda 1 MB de nomes para os erros dela; um teste além disso aparece pelo id e ainda se abre.

Um teste é identificado pelo repositório, a ferramenta, o projeto, o arquivo e o título completo. Mudar o nome de um teste, ou passá-lo para outro arquivo, começa um histórico novo; passá-lo para outra linha, não.

## Replay de um teste

**Replay**, na página de um teste, abre a gravação de uma tentativa: a página do aplicativo como ela estava em cada etapa, com o console, a rede e o código do mesmo momento. O botão aparece quando a tentativa deixou uma gravação. Uma lista de tentativas fica acima dele quando o teste rodou mais de uma vez.

Ele abre na etapa que falhou.

- **Page** mostra a página depois da etapa, ou antes dela, com uma marca no que a etapa usou. Uma página mais larga que o bloco é reduzida para caber; **Actual size** a mostra pixel por pixel.
- **A linha do tempo** abaixo dela tem as imagens da tela, uma barra para cada etapa e uma marca para cada erro e requisição que falhou. Clique ou arraste para ir a um momento. O play continua sozinho e encurta as esperas longas.
- **Steps, Error, Console, Network e Source** seguem o momento; uma mensagem ou uma requisição que veio depois fica apagada. Escolha uma linha para ir até lá; uma mensagem ou uma requisição se abre então por inteiro.
- **Compare with** põe uma segunda tentativa ao lado da primeira, etapa por etapa. **Differences** lista o que uma delas fez, imprimiu ou recebeu e a outra não.
- **O endereço** guarda a etapa, a lista e a segunda tentativa, então um link mostra o mesmo momento a um colega. Voltar leva de volta ao teste.

| Tecla | Faz |
| --- | --- |
| `←` `→` | A etapa anterior ou seguinte que age na página ou a confere |
| `↑` `↓` | Em uma lista, a linha acima ou abaixo |
| `Home` `End` | A primeira ou a última etapa |
| `Space` | Play ou pausa |
| `b` | A página antes da etapa, ou depois dela |

### De onde vem uma gravação

| Suíte | O que guardar |
| --- | --- |
| Playwright 1.49 a 1.66 | O trace: `trace: 'on-first-retry'` ou `'retain-on-failure'`, no relatório blob ou anexado a um arquivo JUnit. As opções `snapshots`, `screenshots` e `sources` dele dão as páginas, as imagens e o código; as três estão ligadas, a não ser que a sua configuração as desligue |
| Cypress | O [gravador](#record-the-steps-of-a-cypress-test) no arquivo de suporte |
| Qualquer outra suíte de navegador | O [mesmo script](../REPLAY.md#record-any-other-suite), iniciado pela própria suíte |

- **Outra versão do Playwright** pode escrever um trace que este servidor não consegue ler. A página diz então qual é a versão e oferece o download, que `npx playwright show-trace trace.zip` abre.
- **O que a gravação não tem** é dito no lugar em que estaria, com a opção que o acrescenta.
- **Tamanho.** Um arquivo de até 32 MB é buscado no GitHub uma vez e fica por um tempo no cache privado do servidor. Um maior é lido no lugar, só as partes de que uma etapa precisa, quando o artefato foi enviado com `compression-level: 0`; os traces já são comprimidos, então isso custa pouco espaço. Em um artefato comprimido, ele tem de ser buscado inteiro, uma vez.
- **Por quanto tempo.** Uma gravação se abre até o GitHub apagar o artefato.

As páginas vêm de um teste, então aparecem como imagens que dá para ler e selecionar: nenhum script roda nelas, elas não carregam nada de nenhum endereço, e um clique nelas não faz nada ([como](../SECURITY-MODEL.md#pages-of-a-replay)).

## Ao longo do tempo

**Tests**, na barra lateral, na visão **Results**, mostra como foram as suítes de todos os repositórios seguidos, ou do que você escolher, no intervalo de tempo da página, seja qual for a linguagem.

- **Overview** diz quantos testes falham e quantos são instáveis, quantas execuções passaram limpas e quanto tempo uma leva. Abaixo desses números ficam os testes que precisam de atenção, os erros mais comuns e um gráfico ao longo do tempo: as execuções ou os testes por resultado, a duração de uma execução, a parte de execuções que falham e a de instáveis, ou o tamanho da suíte, um ponto por dia, ou por hora em um intervalo de até dois dias. Um clique em uma coluna abre as execuções por trás dela. Cada número e cada lista têm o caminho para todas as linhas.
- **Suites** tem uma linha para o que uma ferramenta roda em um repositório: quantas execuções falharam, quantas foram instáveis, o tempo e o tamanho. Uma linha abre a visão geral daquela suíte.
- **Runs**, **Files** (pacotes ou classes, quando a ferramenta escolhida os tem), **Tests** e **Errors** são as listas. **Tests** tem três: todos, com os que falharam em mais execuções primeiro, os instáveis e os mais lentos. Uma linha diz em quantas das execuções dele o teste falhou ou foi instável. Um teste instável é instável **often** (muitas vezes) quando teve um dos dois sinais em 20% ou mais das execuções em que rodou, **sometimes** (às vezes) a partir de 5% e, abaixo disso, **rarely** (raramente).
- **Um teste ou um erro se abre ao lado da lista dele**: um teste com os resultados anteriores, um erro com o texto inteiro e os testes que o tiveram. A lista não sai do lugar, o endereço guarda o que está aberto, e em uma janela estreita ele fica por cima da lista.
- **Os filtros** valem para todas as seções: ferramenta, branch, projeto, tag, sistema e autor. Um filtro aparece quando as execuções do intervalo têm dois valores dele. Eles ficam no endereço, então um link abre a mesma visão. Uma execução guardada antes de os filtros existirem não tem autor, sistema nem tag.

- **Tests in a run** diz se a suíte cresce: os testes da execução do meio de cada dia, com a mudança desde o primeiro dia do intervalo. Várias ferramentas de uma execução contam juntas. Uma execução em que falta um shard, ou cujo relatório só lista falhas, não conta, então um shard perdido nunca parece teste apagado. Com vários repositórios na página, a execução do meio mistura as suítes deles; escolha um para ler o crescimento dele.
- **Errors** diz qual erro custa mais: quantas tentativas falharam com ele, contando as novas tentativas, em quantos testes e execuções, quanto tempo essas tentativas levaram e quando ele foi visto pela primeira e pela última vez. Cada teste de um erro se abre na execução mais nova em que ele o teve. Os erros de dois repositórios nunca são somados. O agrupamento, e o que ele não consegue separar, é o [descrito acima](#how-to-read-the-results).
- **Save as CSV**, no menu no fim da linha das abas, salva a lista da tela com todas as linhas do intervalo, e não só as que aparecem (uma lista mostra no máximo 300): suítes, execuções, arquivos, testes, testes instáveis e mais lentos, erros, os testes com um erro, o histórico de um teste e, em uma execução, os testes dela. Um fato que não está disponível é uma célula vazia. Uma célula que começa com `=`, `+`, `-`, `@`, uma tabulação ou uma quebra de linha ganha um apóstrofo, para que uma planilha não a rode como fórmula. O texto de um erro só está no arquivo para quem tem `export`.

## Quantas máquinas

Acima da Timeline de uma execução concluída está o que outro número de máquinas mudaria, por exemplo: *7 machines instead of 4, files divided by time: 3m 40s, 3m 09s less, 3 more machine minutes* (7 máquinas em vez de 4, com os arquivos divididos pelo tempo: 3m 40s, 3m 09s a menos, 3 minutos de máquina a mais). O botão ao lado compara todos os números, de uma máquina até o dobro de hoje: quanto tempo a execução levaria e o tempo de todas as máquinas somado, que é a parte que custa dinheiro.

- **Como é calculado.** Os arquivos são divididos pelos tempos que tiveram nesta execução: os mais longos primeiro, cada um para a máquina com menos trabalho. Testes que rodaram ao mesmo tempo podem ficar em máquinas diferentes; testes que esperaram um pelo outro, não. Uma máquina também custa o que as desta execução gastaram fora dos testes: checkout, instalação, envio.
- **Arquivos divididos pelo tempo.** A opção `--shard` do Playwright divide pelo número de testes ou de arquivos, e não pelo tempo deles, então uma execução também pode ganhar sem outra máquina: a frase diz então que o número de hoje basta e quanto tempo a divisão economizaria. Para chegar a esses tempos, quem divide a suíte precisa saber quanto cada arquivo leva.
- **O melhor número** é o menor cujo tempo fica a até 10% do mais curto. Mais máquinas custam o tempo de início delas e ganham pouco.
- **O que define o limite.** Quando um arquivo é mais longo que a parte de uma máquina, mais máquinas não ajudam, e a frase diz qual é o arquivo. Divida-o, ou deixe os testes dele rodarem em paralelo. O limite também pode ser um teste, testes que esperam um pelo outro ou um job que roda ao lado dos shards.
- **Uma máquina sem nada para rodar** conta entre as de hoje, e a frase diz isso primeiro. É comum quando a suíte é dividida pelo tempo e tem poucos arquivos.
- **Quanto confiar.** A última linha da comparação faz a mesma conta para a execução como ela foi, ao lado do tempo que ela levou de verdade. Acima de 10% de diferença não há previsão.
- **Quando não está disponível.** O relatório não tem horários de início (Cypress sem o arquivo de resultados, JUnit), um shard não deixou relatório ou parou antes, a tentativa manteve resultados de uma anterior, as máquinas rodaram listas diferentes de testes, ou o job de uma máquina não foi encontrado na execução. A página diz qual é o caso.

## Abrir uma issue

**New issue**, na página de um teste que falhou ou é instável, abre o formulário de uma issue nova no GitHub e, quando a configuração [indica um projeto](../CONFIG.md#issues), no Jira. O texto já está lá: o teste, a execução, a branch e o commit, desde quando ele falha e com que frequência, e as primeiras linhas do erro. Você lê e envia na sua própria sessão. O Mitoshi não envia nada e não precisa de token para isso.

- Um link tem um limite, então um erro longo é cortado, e o texto diz quantas linhas dele estão ali. **Copy the text** leva até 60 linhas, para qualquer outra ferramenta de issues e para um formulário que abre sem o texto.
- Tudo o que vem do CI fica dentro de código, então o nome de um teste não pode mencionar uma pessoa nem carregar uma imagem na sua issue.
- Sem a permissão `export`, o texto não traz o erro, e o menu diz isso.
- O endereço do teste só está no texto quando o Mitoshi tem um endereço que outras pessoas conseguem abrir, ou seja, não em `127.0.0.1`.

## Deixar um teste de lado

**Quarantine**, na página de um teste que falhou ou é instável e no histórico de um teste, tira as falhas dele de todo veredito por 7, 30 ou 90 dias, ou sem data para acabar. Ela pede um motivo e guarda quem fez. A falha continua na página com a marca dela, e quando chega o dia ela volta a contar sozinha. Em um time, só um admin pode fazer isso. [O que uma quarentena muda](14-concepts.md#flaky-tests-and-quarantine).

## Um selo para o README

Um selo mostra a qualquer pessoa, sem login, como terminaram os testes da execução concluída mais nova. Ele não existe até a configuração [listar o repositório](../CONFIG.md#badges). Escolha o repositório na visão **Results** de **Tests**, abra o menu no fim da linha das abas e escolha **Badge for a README** (selo para um README): ele dá as linhas para a configuração e, quando elas estão lá, a imagem e o Markdown para colar:

```md
[![Test results](https://mitoshi.example.com/badge/acme/shop.svg)](https://mitoshi.example.com/tests?var-repo=acme/shop)
```

| Ele diz | Quando |
| --- | --- |
| `passed` | Nenhum teste falhou no fim, e se sabe que todo teste planejado rodou ou foi pulado de propósito |
| `3 failed` | Esse número de testes falhou na última tentativa, somando todas as ferramentas, projetos e shards da execução |
| `unknown` | Ninguém pode dizer: nenhuma execução tem resultados ainda, a execução foi interrompida, ou falta um shard ou um relatório. Também quando uma execução mais nova do workflow não deixou resultados, e ela ou os últimos resultados têm uma falha |

- Vale a branch padrão. Acrescente `?branch=release` para outra branch e `?workflow=e2e` para um workflow entre vários: os dois só aceitam os nomes que a configuração lista, e qualquer outro nome diz `unknown`.
- Um pull request nunca muda o selo, nem mesmo um que vem de uma branch com o mesmo nome. Um workflow que testa pull requests a partir da branch padrão, com `workflow_run` ou `issue_comment`, muda; nesse caso, indique outro workflow no endereço.
- Quando só os jobs que falharam rodam de novo, as duas tentativas contam juntas. Iniciar de novo uma execução antiga não muda nada.
- Um resultado tem no máximo um minuto de idade, e o GitHub pede a imagem de novo a cada vez que alguém abre o README. O proxy de imagens dele precisa alcançar o seu servidor, então um selo em `127.0.0.1`, ou atrás de um login da sua rede, continua quebrado ali.
- O que ele pode e não pode dizer a uma pessoa de fora está em [segurança](12-security-and-verification.md#the-badge).

## Quem pode ver o quê

Os resultados precisam de `read_runs`. O texto dos erros, as etapas e a mídia precisam também de `export`, como os logs dos jobs, porque uma tela pode mostrar dados que o GitHub não esconde. Todo download de um trace é auditado. A mídia só é servida a partir do artefato da execução pedida, imagens e vídeos são reconhecidos pelos bytes deles, e qualquer outra coisa, inclusive uma página, é um download. Defina [`tests.media: off`](../CONFIG.md#tests) para não servir nenhuma.

Um [replay](#replay-a-test) precisa das mesmas permissões que o trace de que ele vem, e abrir um é auditado como um download. Um trace baixado se abre com `npx playwright show-trace trace.zip`.

## O que uma mudança fez

**Compare**, na aba Tests de uma execução, e **Tests**, na página de um pull request, dizem o que uma mudança fez com cada suíte. Uma execução é comparada com a base dela: a execução mais nova antes dela, do mesmo workflow e com relatórios de teste, na branch para onde vai o pull request. Uma execução sem pull request é comparada com a branch padrão.

| Lista | Os testes |
| --- | --- |
| New failures (falhas novas) | falharam aqui e passaram no resultado anterior mais novo na branch de base |
| Failures with nothing to compare with (falhas sem comparação) | falharam aqui e não têm resultado na branch de base |
| Known failures (falhas conhecidas) | falharam aqui e na branch de base |
| Fixed (consertados) | falharam na base e passaram aqui. Um teste que sumiu, foi pulado ou é instável aqui não conta como consertado |
| Newly flaky, Flaky before too, No longer flaky (instáveis agora, já antes, não mais) | precisaram de uma nova tentativa só aqui, nas duas execuções ou só na base |
| Added, Removed (acrescentados, tirados) | existem só aqui, ou só na base. Um teste que mudou de nome é um de cada |
| In changed spec files (em specs alteradas) | estão em um arquivo de spec que o pull request muda |

- **Rode a suíte também na branch de base**, a cada push ou uma vez por dia. Uma suíte que só roda em pull requests não tem base, e aí ninguém consegue separar uma falha nova de uma conhecida.
- **O que não se sabe não é zero.** Quando falta um shard ou um artefato, ou a execução ainda está em andamento, uma lista diz "at least 3" (pelo menos 3), e os testes tirados ficam de fora, porque podem estar só atrasados ou perdidos. A página diz o que falta.
- Um arquivo JUnit não informa novas tentativas, então não dá para comparar testes instáveis com um.

Scripts leem o mesmo em `GET /api/run/e2e/compare` e `GET /api/pr/e2e` ([contrato](../../CONTRACT.md#a-test-suite-and-its-base)), e agentes pela ferramenta `get_e2e_comparison` ([o caminho até o conserto](17-agent-task-guides.md#repair-the-browser-tests-that-a-change-broke)).

## No pull request

O [`mitoshi analyze`](10-cli-tui-mcp.md#analyze) leva a comparação para o GitHub: `--comment` mantém atualizado um comentário no pull request, e `--status` define um status de commit que uma regra de branch pode exigir. Ele não precisa de servidor. Acrescente um último job ao workflow que roda a suíte:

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
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$GITHUB_RUN_ID" --format md --comment --status
        env:
          GH_TOKEN: ${{ github.token }}
```

- **`needs` cita todos os outros jobs do workflow**, também os que não têm testes. A execução conta como completa quando só este job está aberto. Com outro aberto, o status fica pendente e o comentário diz que a execução ainda está em andamento.
- **`if: ${{ always() }}`** inicia o job também depois de um que falhou ou foi cancelado, que é quando ele importa.
- **Permissões.** `actions: read` é para as execuções e os artefatos delas, `contents: read` para o checkout, que traz o seu `mitoshi.yaml`, `pull-requests: write` para o comentário e `statuses: write` para o status. Deixe de fora as que você não usa; sem o comentário, `pull-requests: read` basta para achar a branch de base.
- **O comentário** tem os números das duas execuções, as falhas novas com a primeira linha de cada erro e os testes conhecidos, consertados e instáveis, recolhidos. Depois deles vêm os achados da execução. Nomes e erros ficam dentro de código, então um teste não pode mencionar uma pessoa nem carregar uma imagem ali.
- Acrescente `--summary` para ter o mesmo texto no resumo da execução.
- **Dois workflows com testes** precisam de dois nomes para os status deles, como `--status-name 'mitoshi / nightly'`. Cada workflow mantém um comentário próprio no pull request.
- **Testes em quarentena.** Com uma [lista deles](10-cli-tui-mcp.md#tests), `--quarantine quarantine.json` mostra as falhas deles à parte e as deixa fora do status. O arquivo pode vir do seu servidor em uma etapa anterior, ou ficar no repositório.

### Um status que uma regra de branch pode exigir

Acrescente `mitoshi / tests` às checagens obrigatórias da branch. Exija o status, e não o job: o job fica verde quando conseguiu enviar o status, inclusive um vermelho.

| Status | Quando |
| --- | --- |
| Verde | Todos os relatórios estão lá, e não falharam mais testes do que você permite |
| Vermelho, com os números | Falharam, ou foram instáveis, mais testes do que você permite. Sem limites definidos, basta um que falhou |
| Vermelho, com o motivo | Falta um relatório, um shard ou um artefato, ou testes não rodaram. Resultados que faltam nunca ficam verdes |
| Pendente | Outro job da execução ainda está em andamento |

Os limites são [`tests.limits`](../CONFIG.md#tests) no `mitoshi.yaml`. Este deixa passar as falhas que a branch de base já tem, e nenhuma nova:

```yaml
tests:
  limits: { new_failed: 0 }
```

- Uma falha sem nada com que comparar conta como nova.
- Na execução de um pull request, os limites vêm dos arquivos desse pull request, então ele pode mudá-los. O segundo workflow abaixo os pega da branch padrão.
- Um job que morre antes de enviar o relatório dele deixa um shard faltando, ou um projeto ou uma ferramenta que só a base tem. Uma suíte dividida à mão, ou que ainda não tem base, pode perder um job sem deixar rastro, então exija também os jobs dela.

### Pull requests de forks

O GitHub dá à execução de um fork um token que só pode ler, então o último job não consegue enviar o comentário nem o status, e falha. Use um workflow próprio no lugar do último job. Ele começa quando o outro termina e funciona para qualquer pull request:

```yaml
name: browser test report
on:
  workflow_run:
    workflows: [ci]
    types: [completed]
permissions: {}
jobs:
  report:
    runs-on: ubuntu-latest
    permissions:
      actions: read
      contents: read
      pull-requests: write
      statuses: write
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: '1.27'
      - run: go install github.com/versatile-sh/mitoshi/cmd/mitoshi@<commit-sha>
      - run: mitoshi analyze "$RUN_URL" --format md --comment --status
        env:
          RUN_URL: ${{ github.event.workflow_run.html_url }}
          GH_TOKEN: ${{ github.token }}
```

`workflows` traz o `name` do workflow que roda a suíte. O GitHub pega este arquivo, e o checkout, da branch padrão, então um pull request não consegue mudar nem o job nem os limites. Nunca faça checkout do código do pull request aqui, nem o rode: este job tem um token que pode escrever.

## API e agentes

As rotas são `GET /api/run/e2e`, `/api/run/e2e/tests`, `/api/run/e2e/causes`, `/api/run/e2e/test`, `/api/run/e2e/timeline`, `/api/run/e2e/media`, `/api/run/e2e/replay`, `/api/e2e`, `/api/e2e/suites`, `/api/e2e/specs`, `/api/e2e/tests`, `/api/e2e/errors`, `/api/e2e/errors/tests` e `/api/e2e/history` ([contrato](../../CONTRACT.md)); as listas aceitam `format=csv`. Os agentes têm `list_e2e_runs`, `get_e2e_run`, `get_e2e_test`, `get_e2e_history`, `list_e2e_errors`, `get_e2e_machines` e `get_e2e_replay` ([agentes](15-agents.md)).
