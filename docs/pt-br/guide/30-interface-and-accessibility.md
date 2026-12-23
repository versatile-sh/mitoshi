# Interface e acessibilidade

<!-- description: Quais botões, links e campos os seus testes de navegador usam, quais nenhum teste toca e que problemas de acessibilidade as páginas têm. -->

Duas perguntas sobre as páginas que os seus testes de navegador abrem: quais controles da interface os testes usaram, e que problemas de acessibilidade essas páginas têm? O Mitoshi responde às duas com arquivos que os testes deixam como artefatos da execução. Não há nada para instalar, nem chave, nem outro serviço.

- **Interface.** Um script desta página anota cada link, botão e campo que um teste tem à frente, e quais deles o teste usou. O Mitoshi junta os arquivos de todas as máquinas e mostra a parte em uso, um mapa de cada tela, as telas que nenhum teste abriu e o que uma mudança acrescentou sem um teste.
- **Acessibilidade.** Se os seus testes conferem páginas com o [axe](https://github.com/dequelabs/axe-core) ou o [pa11y](https://github.com/pa11y/pa11y-ci), o Mitoshi lê o JSON que essas ferramentas escrevem, junta os problemas de todas as páginas e separa os novos dos que a branch de base já tem.

Cada um funciona sem o outro. O Mitoshi não traz nenhuma parte do axe nem do pa11y e não tem ligação com os autores deles.

## Colete a interface

1. Salve o [coletor](#the-collector) do fim desta página como `mitoshi-interface.js`. O Playwright e o Cypress usam o mesmo arquivo.
2. Acrescente o arquivo pequeno da sua ferramenta, abaixo, na mesma pasta.
3. Envie a pasta `mitoshi-interface` no workflow.

Em um projeto TypeScript, dê aos arquivos o final `.ts`; o conteúdo continua o mesmo.

O coletor fica em silêncio quando algo falha: um teste nunca falha por causa dele, e ele não abre nenhuma conexão. Para ver que funciona, rode um teste e procure a pasta `mitoshi-interface`.

### Playwright

```js
// interface-fixture.js
// @ts-nocheck
import { test as base } from '@playwright/test'
import { appendFileSync, mkdirSync } from 'node:fs'
import { relative } from 'node:path'
import { env, pid } from 'node:process'
import { observe, record, rules } from './mitoshi-interface'

export { expect } from '@playwright/test'

export const interfaceCoverage = {
  context: async ({ context, baseURL }, use, info) => {
    const book = record()
    const { shard, rootDir } = info.config
    try {
      const hosts = rules.hosts.length > 0 || !baseURL ? rules.hosts : [new URL(baseURL).host]
      await context.exposeBinding('mitoshiInterface', (_, part) => book.add(part))
      await context.addInitScript(observe, { ...rules, hosts, trusted: true, channel: 'mitoshiInterface' })
    } catch {}
    await use(context)
    try {
      const looks = context.pages().map((page) => page.evaluate(() => globalThis.__mitoshiInterface?.()))
      await Promise.race([Promise.allSettled(looks), new Promise((done) => setTimeout(done, 1000))])
      const lines = book.lines({
        tool: 'playwright',
        spec: relative(rootDir, info.file),
        project: info.project.name,
        title: info.titlePath.slice(1),
        shard: shard ? [shard.current, shard.total] : undefined,
      })
      mkdirSync('mitoshi-interface', { recursive: true })
      appendFileSync(`mitoshi-interface/${env.GITHUB_RUN_ATTEMPT ?? 1}-${shard?.current ?? 0}-${pid}.jsonl`, lines)
    } catch {}
  },
}

export const test = base.extend(interfaceCoverage)
```

Nos seus testes, importe `test` e `expect` deste arquivo, e não de `@playwright/test`. Se você tem fixtures próprias, pegue `base` do seu arquivo na primeira linha e importe `test` deste.

Um teste que cria o próprio contexto com `browser.newContext()` não é observado.

### Cypress

```js
// cypress/support/e2e.js
// @ts-nocheck
import { observe, record, rules } from './mitoshi-interface'

const machine = Cypress.expose ? Cypress.expose('mitoshiInterface') : Cypress.env('mitoshiInterface')

if (machine && Cypress.testingType === 'e2e') {
  const baseUrl = Cypress.config('baseUrl')
  const hosts = rules.hosts.length > 0 || !baseUrl ? rules.hosts : [new URL(baseUrl).host]
  let book = record()
  let page

  Cypress.on('window:before:load', (win) => {
    try {
      page = win
      observe({ ...rules, hosts, trusted: false, send: (part) => book.add(part) }, win)
    } catch {}
  })

  beforeEach(() => {
    book = record()
  })

  afterEach(() => {
    let lines = ''
    try {
      page?.__mitoshiInterface?.()
      lines = book.lines({
        tool: 'cypress',
        spec: Cypress.spec.relative,
        project: Cypress.browser.name,
        title: Cypress.currentTest.titlePath,
        shard: machine.shards > 0 ? [machine.shard, machine.shards] : undefined,
      })
    } catch {}
    if (lines) cy.task('mitoshi:interface', lines, { log: false })
  })
}
```

```js
// cypress.config.js
const { defineConfig } = require('cypress')
const { appendFileSync, mkdirSync } = require('node:fs')
const { env, pid } = require('node:process')

const { GITHUB_RUN_ATTEMPT = 1, SHARD = 0, SHARDS = 0 } = env

module.exports = defineConfig({
  expose: { mitoshiInterface: { shard: Number(SHARD), shards: Number(SHARDS) } },
  e2e: {
    setupNodeEvents(on) {
      on('task', {
        'mitoshi:interface': (lines) => {
          try {
            mkdirSync('mitoshi-interface', { recursive: true })
            appendFileSync(`mitoshi-interface/${GITHUB_RUN_ATTEMPT}-${SHARD}-${pid}.jsonl`, lines)
          } catch {}
          return null
        },
      })
    },
  },
})
```

Ponha `expose` e a task na configuração que você já tem, por exemplo a que escreve os seus [resultados](27-end-to-end-tests.md#cypress). Sem `expose` o arquivo de suporte não faz nada, então dá para deixá-lo de fora onde você não quer arquivos. Defina `SHARD` e `SHARDS` em um job que roda uma parte da suíte. Antes do Cypress 15.10, escreva `env` no lugar de `expose`.

Testes de componente e páginas dentro de `cy.origin` não são observados.

### Envio

```yaml
- uses: actions/upload-artifact@v4
  if: ${{ !cancelled() }}
  with:
    name: interface-${{ matrix.shard }}
    path: mitoshi-interface
    if-no-files-found: ignore
    retention-days: 14
```

O Mitoshi lê todo artefato com `interface`, `a11y`, `accessib`, `axe` ou `pa11y` no nome, e os que trazem os seus [relatórios de teste](27-end-to-end-tests.md#which-artifacts-are-read). Você também pode acrescentar a pasta ao artefato do relatório: os dois são lidos de um download só.

### O que só você sabe

O coletor junta o que muda de um teste para outro: `/orders/1042` e `/orders/7` são uma tela, `/orders/:id`, e "Delete order 1042" é o botão "Delete order #". O que ele não consegue adivinhar você escreve em `rules`, no topo do arquivo:

| Regra | Exemplo | Significado |
| --- | --- | --- |
| `views` | `['/shop/:product', '/reports?tab']` | Rotas que trazem um nome, que senão seriam uma tela para cada nome, e parâmetros que abrem outra tela. Qualquer outro parâmetro fica de fora |
| `names` | `{ '.result > button': 'Open a result' }` | Um nome para controles que levam o nome dos dados deles, ou que mudam de nome quando são usados, como "Pay" e "Paid" |
| `shared` | `'.product-header, .skip-link'` | Partes que várias telas têm em comum, além da navegação e do cabeçalho da página. Os controles delas contam uma vez, e não de novo em cada tela |
| `skip` | `'#chat, .cookie-banner'` | Um seletor do que não cabe a você testar |
| `hosts` | `['shop.example', 'admin.example']` | Os hosts da sua aplicação, quando ela tem mais que o da URL de base. Uma página de qualquer outro host não é observada |

### O que conta como usado

Um controle é usado quando um teste clica ou toca nele, digita ou escolhe algo nele, ou aperta Enter ou a barra de espaço nele; em uma lista, uma aba ou um controle deslizante, as setas do teclado também contam. Passar o ponteiro por cima ou chegar até ele com a tecla Tab não conta. As conferências também não: um botão que um teste só olha não está em uso.

Com o Playwright, um evento criado por um script, como `dispatchEvent('click')`, não conta. O Cypress cria todos os eventos assim, então ali um clique que a própria página faz também conta.

### Quanto custa

Medido no painel do Mitoshi com 60 dos próprios testes de layout dele, Playwright 1.66 e Chromium sem janela. Uma olhada em uma página de cerca de 1.000 elementos e 80 controles leva de 3 a 5 ms, e a primeira de 5 a 14 ms. Um teste deu 12 olhadas em média, o que dá 37 ms na página (28 ms de costume, 120 ms no mais lento) e 10 ms no fim: cerca de 3% de um teste de 1,8 segundo. Os arquivos desses 60 testes somaram 354 KB antes da compressão. Uma página é olhada antes e depois de uma ação, antes de sumir e no fim do teste; nada roda por tempo.

### O que não é visto

- Um elemento sem papel, a que uma pessoa não consegue chegar com o teclado, como um `div` que responde ao clique. Isso já é um problema de acessibilidade por si só.
- Uma mensagem que aparece e some sozinha, sem uma ação antes ou depois dela.
- O que está dentro de um frame de outra origem ou de um shadow root fechado.
- Mais de 2.000 controles de uma página.

## Confira a acessibilidade

O Mitoshi lê o resultado da ferramenta como ele é. Rode a ferramenta nas páginas que importam, no estado que importa: com o diálogo aberto, com o formulário em erro.

### axe com Playwright

Anexe o resultado do [`@axe-core/playwright`](https://playwright.dev/docs/accessibility-testing) ao teste. O relatório blob o leva junto, e o Mitoshi sabe de qual teste ele é:

```js
import AxeBuilder from '@axe-core/playwright'
import { test } from './interface-fixture'

test('the cart can be used by everybody', async ({ page }, info) => {
  await page.goto('/cart')
  const results = await new AxeBuilder({ page }).analyze()
  await info.attach('axe', { body: JSON.stringify(results), contentType: 'application/json' })
})
```

Este teste não falha quando há problemas. Os [limites](#limits) podem falhar, e só para os novos.

### axe com Cypress

O [`cypress-axe`](https://github.com/component-driven/cypress-axe) põe o axe na página. Salve o resultado inteiro, que também diz quando uma página está limpa:

```js
// cypress/support/e2e.js
import 'cypress-axe'

Cypress.Commands.add('saveAccessibility', () => {
  cy.injectAxe()
  cy.window()
    .then((win) => win.axe.run({ resultTypes: ['violations', 'incomplete'] }))
    .then((results) => cy.writeFile(`mitoshi-interface/axe-${Date.now()}.json`, results))
})
```

### pa11y-ci

```sh
npx pa11y-ci --json > mitoshi-interface/pa11y.json || true
```

A pasta `mitoshi-interface` precisa existir. O pa11y termina com um erro quando encontra algo; o `|| true` deixa a decisão para os [limites](#limits).

Outras ferramentas também funcionam quando salvam o que `axe.run()` devolve, uma lista desses resultados, ou `{ "url": "…", "violations": […] }`, em um arquivo com o final `.json`.

## Em uma execução

A aba Tests de uma execução tem mais duas visões ao lado das suas ferramentas de teste.

**Interface** lista as telas que os testes abriram, com a que mais precisa de um teste primeiro: os controles em uso, os novos e os problemas de acessibilidade. As telas que nenhum teste abriu, embora um link leve até lá, ficam abaixo. A lista **Controls** (controles) tem uma linha para cada controle, com filtros por estado, tipo e lugar.

Uma tela se abre no mapa dela, em que cada controle fica no seu lugar e tem o tamanho com que o navegador o desenhou. Uma caixa cheia foi usada por um teste, uma tracejada não foi, e um triângulo marca um problema de acessibilidade. A lista ao lado do mapa tem os mesmos controles. Escolha uma caixa ou uma linha para ver quais testes usaram o controle. Quando nenhum usou, ela cita os testes que abrem a tela e poderiam usá-lo.

- O mapa mostra a página no momento em que um teste tinha mais controles à frente. O que havia ali em outros momentos é a camada **Other states of the page** (outros estados da página); cada diálogo, menu ou janela pequena é uma camada própria.
- Testes que rodam em vários tamanhos de janela dão um mapa para cada tamanho.
- No teclado, o mapa é uma parada só. As setas vão de caixa em caixa, e Enter abre o controle.

**Accessibility** lista os problemas, os novos primeiro e depois os piores. Cada um se abre no que a ferramenta disse, nos critérios de sucesso e nas telas que têm o elemento. **Rules** os conta por regra, **Fixed** traz os problemas da base que sumiram, e **To review** o que a ferramenta deixa para uma pessoa julgar.

**Copy controls for AI** copia os controles sem um teste, e **Copy problems for AI** os problemas com a regra e o lugar deles, como uma tarefa para um agente. **CSV** salva a lista inteira.

## Ao longo do tempo

A visão **Interface** de Tests, no menu, mostra os repositórios seguidos no intervalo de tempo. A visão geral conta os controles em uso, as telas que nenhum teste toca ou abre e os problemas de acessibilidade, sempre na execução mais nova de cada workflow. Abaixo dos números ficam as telas com a menor cobertura, as regras que voltam e um gráfico por dia.

Três listas guardam tudo, com o que precisa de trabalho primeiro:

- **Workflows**: a execução mais nova de cada workflow. Uma linha abre essa execução.
- **Views**: uma linha abre o mapa da tela ao lado da lista.
- **Accessibility**: as regras pela quantidade de execuções em que acharam algo. Uma linha abre a regra ao lado da lista, com a forma de corrigir e os elementos que têm o problema.

O menu no fim das abas salva as telas ou as regras em CSV.

Ela conta as execuções na branch padrão. Quando um dia tem várias, vale a última a que não falta nenhuma parte. O Mitoshi guarda os números de uma execução quando lê os arquivos, então eles ficam depois que o artefato expira ([quais execuções são lidas](27-end-to-end-tests.md#which-artifacts-are-read)).

## O que uma mudança fez

Uma execução é comparada com a execução anterior mais nova do mesmo workflow na branch de base que tenha esses arquivos: a branch em que o pull request vai entrar, ou a branch padrão. É a regra dos [testes de navegador](27-end-to-end-tests.md#what-a-change-did).

| Palavra | Significado |
| --- | --- |
| New control (controle novo) | A base não o tem naquela tela |
| Without a test (sem teste) | Ele é novo e nenhum teste o usou |
| Lost its test (perdeu o teste) | Um teste o usava na base, e nenhum usa aqui |
| New problem (problema novo) | A base conferiu aquela tela com aquela ferramenta e não o encontrou |
| Known problem (já conhecido) | A base também o tem |
| Not compared (não comparado) | A base não conferiu aquela tela, então ninguém sabe dizer |
| Fixed problem (corrigido) | A base o tem; esta execução conferiu a tela e não o encontrou |

Sem uma execução dessas nada é chamado de novo, e a página diz por quê. Um teste que falha pode parar antes de usar um controle, então uma execução com testes que falharam pode mostrar controles que parecem ter perdido o teste. A página também diz isso.

## No pull request

A página de um pull request mostra, ao lado dos testes de navegador, o que a mudança fez, por exemplo "2 new controls without a test, 1 new accessibility problem" (2 controles novos sem teste, 1 problema novo de acessibilidade). `mitoshi analyze --comment` escreve o mesmo no comentário que mantém, com os nomes dos controles e dos problemas. O workflow é o dos [testes de navegador](27-end-to-end-tests.md#in-the-pull-request).

### Limites

Os dois começam desligados. `mitoshi analyze` termina com o código de saída 3 quando um não é cumprido, o que faz o job falhar:

```sh
mitoshi analyze "$RUN_URL" --min-interface-coverage 60 --max-new-a11y 0
```

| Opção | O job falha quando |
| --- | --- |
| `--min-interface-coverage 60` | Os testes usaram menos de 60% dos controles |
| `--max-new-a11y 0` | Há mais problemas novos de acessibilidade que isso. Os de uma tela que a base não conferiu contam como novos; avisos, notas e o que a ferramenta deixa para uma pessoa julgar não contam |

- **Dado que falta nunca basta.** Sem um arquivo, ou quando falta um shard (a parte de uma máquina) ou um artefato, o comando não sabe dizer, avisa isso e também termina com 3.
- **Na primeira vez** não há com o que comparar: nenhuma execução anterior da branch de base tem um resultado. Então `--max-new-a11y` não conta, e o comando diz isso.
- Enquanto outros jobs da execução ainda rodam, os limites olham os arquivos que já estão lá. Rode o comando em um job que tenha em `needs` os jobs com os testes.

## Como é contado

- **A parte em uso** é o número de controles que pelo menos um teste usou, dividido pelo número de controles que pelo menos um teste teve à frente. Ela não diz nada sobre uma tela que nenhum teste abriu; essas aparecem à parte, quando um link leva até lá.
- **Um controle** é reconhecido pela tela, pelo papel e pelo nome acessível; um link, pelo lugar a que leva. Sem um nome vale o id de teste, e depois o lugar dele na página. Dez linhas com o botão "Open" são um controle, não dez.
- **Cabeçalho, navegação, lateral e rodapé** da página: um controle que fica ali em várias telas conta uma vez para a aplicação. Uma aba também, e o que a regra `shared` cita.
- **Um diálogo, menu ou janela pequena** faz parte da tela em que se abre. Os controles dele contam separados dos da página abaixo.
- **Um problema de acessibilidade** é uma regra sobre um elemento. O mesmo elemento em dez telas é um problema em dez telas.
- **A gravidade** é a palavra da ferramenta: critical, serious, moderate e minor no axe; error, warning e notice no pa11y. O Mitoshi não acrescenta nenhuma nota própria.
- **Para revisar.** O axe deixa alguns elementos para uma pessoa julgar, por exemplo um texto sobre uma foto. Eles aparecem à parte e não entram em nenhum número.

## Quem pode ver o quê

Uma pessoa com `read_runs` no repositório vê telas, controles, regras e números. O que uma ferramenta de acessibilidade disse sobre um elemento também precisa de `export`, como o texto dos erros ([acesso](07-auth-and-access.md)).

O coletor nunca escreve o valor de um campo. Nos nomes dos controles ele troca números, endereços de e-mail e o que o teste digitou (a partir de três caracteres). Ele não guarda cookies, cabeçalhos nem o endereço completo e, da parte de consulta do endereço, só os parâmetros que você cita. Do HTML que uma ferramenta de acessibilidade cita, o Mitoshi guarda o papel e o nome do elemento.

## API e agentes

As rotas são `GET /api/run/interface`, `/api/run/interface/view`, `/api/run/a11y`, `/api/pr/interface` e `/api/interface`; as listas aceitam `format=csv` ([contrato](../../CONTRACT.md#the-interface-of-a-run)). Os agentes têm `get_interface_coverage`, `get_accessibility_problems` e `list_interface_coverage` ([agentes](15-agents.md)).

O arquivo tem um formato neutro, [`mitoshi.interface/1`](../../CONTRACT.md#the-interface-of-a-run): um objeto JSON por linha, para cada tela que um teste abriu. Qualquer outra ferramenta pode escrevê-lo.

## O coletor

O mesmo arquivo para as duas ferramentas. Mude só `rules`.

```js
// mitoshi-interface.js
// @ts-nocheck

/**
 * What only you know, and all of it is optional.
 * views: routes that hold a name, such as '/shop/:product', and the parameters that open another view, such as '/reports?tab'.
 * names: a name for controls that are called after their data, such as { '.result > button': 'Open a result' }.
 * shared: a selector of parts that several views have in common, such as '.product-header'.
 * skip: a selector of what is not yours to test, such as '#chat'.
 * hosts: the hosts of your application, when it has more than the one of the base URL.
 */
export const rules = { views: [], names: {}, shared: '', skip: '', hosts: [] }

/** Runs inside the page: sends each control when it is first on the screen, and once more when an action reaches it. */
export function observe({ views, names, shared, skip, hosts, trusted, channel, send }, win = window) {
  const { document, location, performance } = win
  const mark = '__mitoshiInterface'
  const attempt = (run) => {
    try {
      return run()
    } catch {
      return undefined
    }
  }
  if (win[mark] || !/^(https?|file):$/.test(location.protocol)) return
  if (win.parent !== win && attempt(() => win.parent[mark])) return
  if (hosts.length > 0 && !hosts.includes(location.host)) return

  const controls = 'a[href],area[href],button,input,select,textarea,summary,[contenteditable],[tabindex],[role]'
  const roles = /^(button|link|textbox|searchbox|combobox|listbox|tree|checkbox|radio|switch|slider|spinbutton|tab|menuitem(checkbox|radio)?)$/
  const choices = /^(option|treeitem)$/
  const cells = /^(gridcell|columnheader|rowheader|row|separator|scrollbar)$/
  const inputs = { button: 'button', submit: 'button', reset: 'button', image: 'button', file: 'button', color: 'button', checkbox: 'checkbox', radio: 'radio', range: 'slider', number: 'spinbutton', search: 'searchbox', hidden: '' }
  const layers = 'dialog,[popover],[role=dialog],[role=alertdialog],[role=menu]'
  const landmarks = 'nav,aside,header,footer,[role=navigation],[role=complementary],[role=banner],[role=contentinfo]'
  const landmark = { nav: 'navigation', aside: 'complementary', header: 'banner', footer: 'contentinfo' }
  const rows = 'tr,li,article,[role=row],[role=listitem]'
  const testIds = ['data-testid', 'data-test-id', 'data-test', 'data-cy', 'data-qa']
  const variable = /^(\d+|[\da-f]{8}-[\da-f-]{27}|(?=.*\d)[\da-f]{7,}|(?=.*\d)[\w-]{16,}|\d{4}-\d\d-\d\d.*|.*@.*)$/i

  const attr = (el, name) => el.getAttribute(name) || ''
  const flat = (text) => text.replace(/\s+/g, ' ').replace(/ ([,.;:!?])/g, '$1').trim()
  const fold = (part) => (variable.test(part) ? ':id' : part.replace(/\d{3,}/g, ':id'))
  const parentOf = (el) => el.parentElement || el.getRootNode().host
  const closest = (el, selector) => {
    for (let n = el; n; n = n.getRootNode().host) {
      const hit = n.closest(selector)
      if (hit) return hit
    }
    return null
  }

  const viewOf = (address) => {
    const url = attempt(() => new URL(address, document.baseURI)) ?? {}
    if (url.protocol !== location.protocol || url.host !== location.host) return ''
    const page = url.protocol === 'file:' ? url.pathname.replace(/.*\//, '/') : url.pathname
    const [route, search = ''] = /^#!?\//.test(url.hash) ? url.hash.split('?') : [page, url.search.slice(1)]
    const before = route === page || /^\/(index\.html)?$/.test(page) ? '' : page
    const host = hosts.length > 1 ? url.host : ''
    const parts = (before + route).replace(/(%[\da-f]{2})+/gi, (text) => attempt(() => decodeURIComponent(text)) ?? text).split('/')
    const query = new URLSearchParams(search)
    for (const rule of views) {
      const [path, keep = ''] = rule.split('?')
      const wanted = path ? path.split('/') : parts.map(fold)
      if (path && (wanted.length !== parts.length || !wanted.every((n, i) => n[0] === ':' || n === parts[i]))) continue
      const kept = keep.split('&').filter((key) => query.get(key))
      return host + wanted.join('/') + kept.map((key, i) => `${i ? '&' : '?'}${key}=${fold(query.get(key))}`).join('')
    }
    return host + parts.map(fold).join('/')
  }

  const isShown = (el) =>
    el.checkVisibility ? el.checkVisibility({ visibilityProperty: true }) : el.getClientRects().length > 0

  const textOf = (node) => {
    let text = ''
    for (const n of (node.shadowRoot || node).childNodes) {
      if (n.nodeType === 3) text += n.data
      else if (n.nodeType === 1 && !/^(script|style|template|select|textarea)$/.test(n.localName) && !n.isContentEditable && attr(n, 'aria-hidden') !== 'true' && isShown(n))
        text += ` ${attr(n, 'aria-label') || attr(n, 'alt') || textOf(n)} `
    }
    return text
  }

  const roleOf = (el) => {
    const [own] = attr(el, 'role').trim().split(/\s+/)
    if (roles.test(own)) return own
    const tag = el.localName
    if (choices.test(own)) return ''
    if (tag === 'button' || tag === 'summary') return 'button'
    if (tag === 'a' || tag === 'area') return el.hasAttribute('href') ? 'link' : ''
    if (tag === 'select') return el.multiple || el.size > 1 ? 'listbox' : 'combobox'
    if (tag === 'input') return inputs[el.type] ?? (el.list ? 'combobox' : 'textbox')
    if (tag === 'textarea' || (el.isContentEditable && !el.parentElement?.isContentEditable)) return 'textbox'
    if (!el.hasAttribute('tabindex') || el.tabIndex < 0) return ''
    if (own) return cells.test(own) ? own : ''
    return el.scrollHeight > el.clientHeight || el.scrollWidth > el.clientWidth ? '' : 'generic'
  }

  const typed = new Map()
  const isText = (part) => part.length > 2 && /\p{L}/u.test(part)
  const plain = (text) => ` ${text.replace(/[^\p{L}\p{N}@]+/gu, ' ').trim()} `

  const withoutData = (name, el) => {
    for (const value of typed.values())
      if (isText(value)) name = name.replace(new RegExp(`(?<!\\w)${value.replace(/[^\w\s]/g, '\\$&')}(?!\\w)`, 'g'), '…')
    const row = closest(el, rows)
    const around = row && row !== el ? plain(flat(textOf(row)).replace(flat(textOf(el)), ' ')) : ''
    const words = name.split(' ')
    let said = ''
    for (let i = 0; around && i < words.length; i++)
      for (let j = i + 1; j <= words.length && j - i < words.length; j++) {
        const some = words.slice(i, j).join(' ')
        if (some.length > said.length && isText(some) && around.includes(plain(some))) said = some
      }
    return said ? name.replace(said, '…') : name
  }

  const nameOf = (el, role) => {
    const given = Object.keys(names).find((selector) => el.matches(selector))
    if (given) return names[given]
    const root = el.getRootNode()
    const labels = attr(el, 'aria-labelledby').split(/\s+/).map((id) => id && root.getElementById(id)).filter(Boolean)
    const hasText = !/^(textbox|searchbox|combobox|listbox|tree|spinbutton|slider|layer)$/.test(role)
    const name = flat(
      labels.map((n) => attr(n, 'aria-label') || textOf(n)).join(' ') ||
        attr(el, 'aria-label') ||
        Array.from(el.labels || [], textOf).join(' ') ||
        (el.localName === 'input' && role === 'button' ? el.value : '') ||
        attr(el, 'alt') ||
        (hasText ? textOf(el) : '') ||
        attr(el, 'title') ||
        attr(el, 'placeholder'),
    )
    return withoutData(name, el)
      .replace(/\S+@\S+/g, '…')
      .replace(/(?<!\S)(?=\S*\d)[\da-f-]{7,}(?!\S)/gi, '#')
      .replace(/\d+([.,:/-]\d+)*/g, '#')
      .slice(0, 80)
  }

  const placeOf = (el) => {
    const parts = []
    for (let n = el; n && parts.length < 4; n = n.parentElement) {
      if (n.id && !/[\d:«]|_r_/.test(n.id)) return [`#${n.id}`, ...parts].join(' > ')
      const same = Array.from(n.parentElement?.children || []).filter((c) => c.localName === n.localName)
      parts.unshift(n.localName + (same.length > 1 ? `:nth-of-type(${same.indexOf(n) + 1})` : ''))
    }
    return parts.join(' > ')
  }

  const holderOf = (el) => {
    const layer = closest(parentOf(el), layers)
    if (layer) return flat(`${attr(layer, 'role') || (layer.localName === 'dialog' ? 'dialog' : 'popover')} ${nameOf(layer, 'layer')}`)
    if (shared && closest(el, shared)) return 'shared'
    const area = closest(el, landmarks)
    if (!area || (/^(header|footer)$/.test(area.localName) && area.closest('main,article,section'))) return ''
    return attr(area, 'role') || landmark[area.localName]
  }

  const describe = (el) => {
    const role = roleOf(el)
    if (!role || !isShown(el) || closest(el, `[aria-hidden=true],[inert]${skip && `,${skip}`}`)) return null
    const to = role === 'link' && el.href && !el.hasAttribute('download') ? viewOf(el.href.baseVal ?? el.href) : ''
    const name = to.includes(':') ? '' : nameOf(el, role)
    const id = testIds.map((a) => attr(el, a)).find(Boolean)
    const one = { role }
    if (name) one.name = name
    if (to) one.to = to.slice(0, 200)
    if (id && !to && (!name || name.includes('…'))) one.test_id = id.replace(/\d+/g, '#').slice(0, 80)
    if (!name && !to && !id) one.at = placeOf(el)
    const holder = holderOf(el)
    if (holder) one.in = holder
    return one
  }

  let clips = new Map()
  const clipOf = (el) => {
    const { body, documentElement } = el.ownerDocument
    if (el === body || el === documentElement) return { left: -Infinity, top: -Infinity, right: Infinity, bottom: Infinity }
    if (clips.has(el)) return clips.get(el)
    const { overflow, position } = win.getComputedStyle(el)
    const outer = clipOf((position !== 'fixed' && parentOf(el)) || body)
    const own = overflow === 'visible' ? outer : el.getBoundingClientRect()
    const clip = { left: Math.max(own.left, outer.left), top: Math.max(own.top, outer.top), right: Math.min(own.right, outer.right), bottom: Math.min(own.bottom, outer.bottom) }
    clips.set(el, clip)
    return clip
  }

  const originOf = (w) => {
    if (w === win) return [win.scrollX, win.scrollY]
    const [x, y] = originOf(w.parent)
    const { left, top } = w.frameElement.getBoundingClientRect()
    return [x + left + w.frameElement.clientLeft, y + top + w.frameElement.clientTop]
  }

  const boxOf = (el) => {
    const label = el.labels?.[0]
    const isDrawn = el.offsetWidth > 3 && el.offsetHeight > 3 && (!el.checkVisibility || el.checkVisibility({ opacityProperty: true }))
    const { left, top, width, height } = (label && !isDrawn ? label : el).getBoundingClientRect()
    const [x, y, clip] = [left + width / 2, top + height / 2, clipOf(parentOf(el))]
    if (x < clip.left || x > clip.right || y < clip.top || y > clip.bottom) return undefined
    const [dx, dy] = originOf(el.ownerDocument.defaultView)
    return [left + dx, top + dy, width, height].map(Math.round)
  }

  const known = new Map()
  const last = { at: 0, took: 0 }

  const find = (root, all) => {
    for (const el of root.querySelectorAll('*')) {
      if (el.shadowRoot) find(el.shadowRoot, all)
      if (el.matches(controls)) all.push(el)
      const inner = el.localName === 'iframe' && attempt(() => el.contentDocument)
      if (!inner?.body) continue
      join(el.contentWindow)
      find(inner, all)
    }
    return all
  }

  const look = ({ used, address = location.href } = {}) => {
    if (!document.body) return
    const start = performance.now()
    clips = new Map()
    const view = viewOf(address)
    const viewport = [win.innerWidth, win.innerHeight]
    const found = new Map()
    for (const el of used ? [used] : find(document, []).slice(0, 2000)) {
      const one = attempt(() => describe(el))
      if (!one) continue
      const key = JSON.stringify([view, viewport, one])
      const same = found.get(key) ?? { ...one, count: 0, off: true }
      same.count++
      same.off &&= el.matches(':disabled') || attr(el, 'aria-disabled') === 'true'
      same.box ??= known.get(key)?.box ?? boxOf(el)
      same.used = Boolean(used || known.get(key)?.used)
      found.set(key, same)
    }
    const elements = [...found].filter(([key, one]) => {
      const old = known.get(key)
      known.set(key, one)
      return !old || JSON.stringify(old) !== JSON.stringify(one)
    })
    const { scrollWidth, scrollHeight } = document.documentElement
    const part = { view, viewport, size: [scrollWidth, scrollHeight], elements: elements.map(([, one]) => one) }
    if (elements.length > 0 || !known.has(view)) send ? send(part) : win[channel](part)
    known.set(view, {})
    if (!used) Object.assign(last, { at: start, took: performance.now() - start })
  }

  const quietly = (run) => (event) => attempt(() => run(event))

  const lookAgain = quietly(({ type }) => {
    if (performance.now() - last.at > (type === 'pointerdown' ? 2 : 10) * last.took) look()
  })

  const onAction = quietly((event) => {
    const { type, key } = event
    if (trusted && !event.isTrusted && !/^(input|change)$/.test(type)) return
    lookAgain(event)
    const el = event.composedPath().find((n) => n.nodeType === 1 && roleOf(n))
    if (!el) return
    if (/^(input|change)$/.test(type)) typed.set(el, String(el.value ?? ''))
    const keys = /^(link|button)$/.test(roleOf(el)) ? /^(Enter| )$/ : /^(Enter| |Arrow|Home|End|Page)/
    if (type !== 'keydown' || keys.test(key)) look({ used: el })
  })

  const join = quietly((w) => {
    for (const type of ['pointerdown', 'keydown', 'click', 'input', 'change']) w.addEventListener(type, onAction, true)
    w.document.addEventListener('load', onLoad, true)
  })
  const onLoad = ({ target }) => target.contentWindow && join(target.contentWindow)

  join(win)
  for (const type of ['beforeunload', 'pagehide']) win.addEventListener(type, lookAgain, true)
  if (win.navigation) win.navigation.addEventListener('navigate', lookAgain)
  else win.addEventListener('hashchange', quietly((event) => look({ address: event.oldURL })), true)
  win[mark] = quietly(() => look())
}

const written = new Map()

/** Joins what the pages of one test sent, one line for each view. A control that an earlier line has is left out, unless this test used it. */
export const record = () => {
  const pages = new Map()
  return {
    add({ view, viewport, size, elements }) {
      const id = JSON.stringify([view, viewport])
      const page = pages.get(id) ?? { view, viewport, size, elements: new Map() }
      pages.set(id, page)
      page.size = page.size.map((n, i) => Math.max(n, size[i]))
      for (const { count, off, box, used, ...one } of elements) {
        const old = page.elements.get(JSON.stringify(one)) ?? { count, off, box, used }
        page.elements.set(JSON.stringify(one), { ...one, count: Math.max(count, old.count), off: off && old.off, box: old.box ?? box, used: used || old.used })
      }
    },
    lines: (test) =>
      Array.from(pages, ([id, { elements, ...page }]) => {
        const old = written.get(id) ?? new Set()
        written.set(id, old)
        const news = [...elements].filter(([key, one]) => one.used || !old.has(key))
        for (const [key] of elements) old.add(key)
        const list = news.map(([, one]) => ({ ...one, count: one.count > 1 ? one.count : undefined, off: one.off || undefined, used: one.used || undefined }))
        return `${JSON.stringify({ format: 'mitoshi.interface/1', ...test, ...page, elements: list })}\n`
      }).join(''),
  }
}
```
