# Replays

<!-- description: O formato de um replay, a gravação de um teste de navegador etapa por etapa, e o script que escreve uma para qualquer suíte. -->

Um replay é uma tentativa de um teste de navegador, etapa por etapa: a página antes e depois de cada uma, imagens da tela, o console, a rede e o código, em uma só linha do tempo. Esta página descreve o modelo `mitoshi.replay/1`, os arquivos de que ele é lido e o script que escreve um arquivo desses para qualquer suíte de navegador. Como usar um replay está em [Resultados dos testes](guide/27-end-to-end-tests.md#replay-a-test).

## O que é lido

| Arquivo | Quem escreve |
| --- | --- |
| Um trace, `trace.zip`, em um relatório blob ou como arquivo do artefato | Playwright 1.49 a 1.66, que são as versões 7 a 10 do formato de trace dele |
| Uma gravação, `*.replay.ndjson` | O gravador do Mitoshi: [Cypress](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test) ou [qualquer outra suíte](#record-any-other-suite) |

O Mitoshi não tenta adivinhar um trace de outra versão: a resposta diz qual é a versão, e o arquivo continua podendo ser baixado. Nada de nenhum dos dois arquivos é executado, e o visualizador de outra ferramenta nunca é servido.

`internal/replay` lê os dois por intervalos de bytes. Um arquivo de até 32 MB é buscado uma vez para o cache privado do servidor. Um maior é lido onde está quando nada em volta dele está comprimido, então um trace de 200 MB só custa os eventos dele e os poucos arquivos da página que aparece. Para ter isso, envie com `compression-level: 0`: um trace já é comprimido. Um trace dentro de um artefato comprimido tem de ser buscado inteiro, uma vez.

## O modelo

`GET /api/run/e2e/replay` responde com tudo, menos as próprias páginas, imagens e arquivos de código. Os tempos são em milissegundos desde a primeira etapa. Um número que aponta para uma lista conta a partir de 1, e 0 ou a falta do campo quer dizer nenhum.

| Campo | O que guarda |
| --- | --- |
| `format`, `tool`, `version`, `browser` | `mitoshi.replay/1` e o que gravou o teste |
| `started_at`, `duration_ms` | O início, como data, que falta quando não é conhecido, e o tamanho da linha do tempo |
| `failed` | A etapa que falhou, a mais interna |
| `steps` | `parent`, `kind` (`action`, `assert`, `group`, `hook`), `name`, `target`, `start_ms`, `end_ms`, `open` quando ela nunca terminou, `error`, `before` e `after` (páginas), `near` quando as páginas são as da etapa anterior, `point` de um clique, `source` (lugares, o mais próximo primeiro), `log` |
| `pages` | `at_ms`, `url`, `width` e `height` da janela |
| `frames` | Imagens da tela: `at_ms`, `width`, `height` |
| `console` | `at_ms`, `level`, `text`, `where`; `uncaught` para um erro que nenhum código tratou, `test` para uma linha que o próprio teste escreveu |
| `requests` | `at_ms`, `duration_ms`, `method`, `url`, `kind`, `status` (0 sem resposta), `failure`, `sent_bytes`, `size_bytes` e `timing` com `dns`, `connect`, `tls`, `send`, `wait`, `receive`; -1 quer dizer que não se sabe |
| `files` | Arquivos de código, com `held` quando o texto deles está ali |
| `errors` | Os erros do teste, por inteiro |
| `missing`, `cut` | As partes que o arquivo não tem e as que não estão completas: `steps`, `pages`, `frames`, `console`, `requests`, `source` |

`/api/run/e2e/replay/page`, `/frame` e `/source` recebem um número, `n`, e dão uma página, imagem ou arquivo.

## Como uma página é mostrada

Uma página é um documento que outra pessoa escreveu, muitas vezes em um pull request. Ela é desmontada e escrita de novo:

- Só ficam os elementos e atributos que mostram algo. Scripts, tratadores de eventos, links, formulários que podem ser enviados, plug-ins, `<base>` e `<meta>` não ficam.
- Estilos, imagens e fontes vêm só do replay e ficam dentro do documento. Todo outro endereço é trocado, também nas folhas de estilo, então uma página não consegue pedir nada.
- Ela é servida com uma política própria, que permite estilos e imagens dentro da página e nada mais, com `sandbox`, e só para um frame do Mitoshi. O frame tem uma origem opaca: nenhum script, nenhum cookie, nenhum armazenamento, nenhum acesso ao painel.

Uma página com mais de 32 MB, 400.000 elementos ou 400 níveis é recusada. Um frame interno da página aparece dentro dela, até cinco níveis.

## Gravar qualquer outra suíte

`mitoshi-replay.js` é um script só, sem nenhuma dependência. Em uma página ele observa o documento, o console e a rede; no Node.js ele escreve o arquivo. Qualquer ferramenta que consegue rodar código na página pode usá-lo: WebdriverIO, Selenium, Puppeteer. Salve-o do seu servidor, `https://mitoshi.example.com/replay/mitoshi-replay.js`, ao lado deste arquivo de apoio:

```js
// replay.mjs
import { readFile, writeFile } from 'node:fs/promises'
import './mitoshi-replay.js'

const script = await readFile(new URL('./mitoshi-replay.js', import.meta.url), 'utf8')

export function recordTest(run, { mask, ...about }) {
  const tape = globalThis.MitoshiReplay.record(about)

  async function inPage(call) {
    const ready = await run('return Boolean(globalThis.MitoshiReplay)')
    if (!ready) await run(`${script}; MitoshiReplay.start(${JSON.stringify({ mask })})`)
    return run(`return MitoshiReplay.${call}`)
  }

  async function look(target) {
    const element = target ? `document.querySelector(${JSON.stringify(target)})` : 'null'
    const { page, news } = await inPage(`look({ target: ${element} })`)
    tape.add(news)
    return page
  }

  return {
    async step(name, target, act) {
      const step = tape.step({ kind: 'action', name, target })
      step.page('before', await look(target))
      try {
        const result = await act()
        step.page('after', await look(target))
        step.end()
        return result
      } catch (error) {
        step.page('after', await look(target))
        step.end(error)
        throw error
      }
    },
    async save(file) {
      tape.add(await inPage('rest()'))
      await writeFile(file, tape.text())
    },
  }
}
```

`run` é como a sua ferramenta roda o corpo de uma função na página:

| Ferramenta | `run` |
| --- | --- |
| WebdriverIO | `(body) => browser.execute(body)` |
| Selenium | `(body) => driver.executeScript(body)` |
| Puppeteer | ``(body) => page.evaluate(`(() => { ${body} })()`)`` |

```js
const replay = recordTest((body) => driver.executeScript(body), { tool: 'selenium', browser: 'chrome', mask: ['.iban'] })
await replay.step('click', '#pay', () => driver.findElement(By.css('#pay')).click())
await replay.save('results/pay.replay.ndjson')
```

Depois cite o arquivo no relatório JUnit do teste, como `[[ATTACHMENT|results/pay.replay.ndjson]]` no `system-out` dele, e envie os dois. No Mocha, a opção `attachments` do `mocha-junit-reporter` escreve essa linha; com outros relatores, escreva a linha a partir do teste.

O script começa em uma página na primeira etapa dela, então as linhas do console de antes não estão lá. Uma ferramenta que consegue rodar código antes de a página carregar, como `evaluateOnNewDocument` do Puppeteer, grava também essas: dê a ela o script seguido de `MitoshiReplay.start()`. O que é mascarado, e o que falta em uma gravação, é o mesmo que no [Cypress](guide/27-end-to-end-tests.md#record-the-steps-of-a-cypress-test).

## O arquivo

Um objeto JSON por linha. A primeira linha tem o formato; as outras podem vir em qualquer ordem. `at` é em milissegundos desde `started_at`.

```json
{"type":"replay","format":"mitoshi.replay/1","started_at":"2026-12-22T10:00:00Z","tool":"selenium","version":"5.0","browser":"chrome 144"}
{"type":"step","id":1,"at":120,"kind":"action","name":"click","target":"#pay","file":"test/pay.test.js","line":14}
{"type":"page","step":1,"when":"before","at":118,"url":"https://shop.example/cart","width":1280,"height":720,"from":1,"root":4,"nodes":[["BUTTON",{"id":"pay",":target":""},"Pay"],["P",0,"Total 46.50"],["BODY",0,2,1],["HTML",{"lang":"en"},3]]}
{"type":"console","at":131,"level":"error","text":"TypeError: total is undefined","where":"https://shop.example/shop.js:41","uncaught":true}
{"type":"request","at":124,"duration":80,"method":"POST","url":"https://shop.example/api/payments","kind":"fetch","status":503}
{"type":"end","id":1,"at":210,"error":"The status never changed"}
{"type":"done","at":212}
```

| Linha | O que guarda |
| --- | --- |
| `step`, `end` | Uma etapa abre com `id`, `kind`, `name` e, quando se sabe, `parent`, `target`, `file`, `line`, `column`. `end` a fecha; com `error`, ela falhou. Uma etapa sem fim aparece como não terminada |
| `page` | O documento em uma etapa, com `when` igual a `before` ou `after`: `url`, `width`, `height`, `dark`, `quirks`, o ponto `x`, `y` de um clique e a árvore |
| `resource` | Uma folha de estilo ou imagem das páginas: `url` com `text`, ou com `data` em base64 |
| `picture` | Uma imagem da tela, `data` em base64, `width`, `height` |
| `source` | Um arquivo de código: `file`, `text` |
| `console`, `request`, `error` | Como no modelo; `error` tem o `text` de um erro do teste |
| `cut` | Uma `part` que o gravador deixou de fora por causa do tamanho |
| `done` | O fim da gravação. Sem ele, as últimas etapas contam como perdidas |

**A árvore.** Um nó é `[tag, attributes, ...children]`, com 0 quando não há atributos. Um filho que é uma string é texto; um número é o id de um nó. Os ids contam pelo arquivo inteiro: o primeiro nó de `nodes` tem o id `from`, e um nó só pode usar ids anteriores ao dele. Assim, uma parte da página que não mudou é escrita uma vez, e uma etapa em uma página de 2.000 elementos custa algumas centenas de bytes. `root` é o id do nó `HTML`.

Atributos com dois-pontos dizem o que não está na marcação: `:value`, `:checked`, `:selected`, `:scroll_top`, `:scroll_left`, `:target` (aquilo em que a etapa agiu), `:current_src`, `:dialog_open`, `:popover_open`, `:shadow_root`, `:style_sheet`, `:address` (de um frame interno) e `:picture` (de um canvas ou de um vídeo, um `resource`).

Um tipo de linha desconhecido é deixado de fora, para que um gravador mais novo possa dizer mais. Outro número depois de `mitoshi.replay/` é outro formato, e a resposta diz qual.

## Limites

| Parte | No máximo |
| --- | --- |
| Um trace ou uma gravação | 512 MB, com até 512 MB de eventos descomprimidos; uma gravação, 256 MB |
| Etapas, requisições, linhas do console, arquivos de código | 10.000, 3.000, 3.000 e 200 |
| Páginas e imagens da tela | 100.000 e 20.000 |
| Uma página | 32 MB, com até 16 MB de imagens e fontes nela, 6 MB para cada uma |
| Um arquivo de código | 2 MB |
| Texto de um erro, de uma linha do console | 8 KB, 4 KB |

O que passa de um limite é deixado de fora e aparece em `cut`; uma página ou um arquivo acima dele é recusado. Um servidor mantém até quatro replays abertos, cada um até três minutos depois do último uso, e lê dois de cada vez.
