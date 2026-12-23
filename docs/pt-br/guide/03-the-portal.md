# O painel

<!-- description: Cada página do Mitoshi no navegador: filtros, busca, menu, uma execução por dentro, filas, tendências e os links que viram cartões. -->

O painel é o que o `serve`, o `watch` e o `server` mostram no navegador. O menu fica à esquerda, a [busca](#search) abre com `ctrl+k` (ou `cmd+k`), e a [ajuda](#help-and-setup) abre com o botão **?** na barra do topo.

Toda página segue os repositórios, o intervalo de tempo e as variáveis escolhidos na barra do topo. O texto que vem do CI (nomes de etapas, títulos, linhas do log) aparece só como texto e nunca é interpretado.

## Filtros, visões salvas e comparação

Os filtros ficam na linha do cabeçalho da página, acima do conteúdo, que rola sozinho enquanto a barra lateral e a do topo ficam paradas. A página de um repositório mostra os filtros no próprio cabeçalho; as páginas da frota, que são as de todos os repositórios, os mostram abaixo da barra do topo. No celular aparecem o primeiro filtro e um botão **Filters** com o número dos outros que estão ligados; o botão abre o resto, as visões salvas e **Clear variables**, que limpa tudo.

| Variável | Valores | Endereço |
|---|---|---|
| **Repository** | Os repositórios seguidos (só nas páginas da frota; um repositório aberto já é o escopo) | `var-repo` |
| **Workflow**, **Branch**, **Event**, **Actor** | Os valores que aparecem nas execuções mostradas | `var-workflow`, `var-branch`, `var-event`, `var-actor` |
| **Branch type** | **Default branch** (a branch padrão do repositório e as execuções agendadas), **Pull request** (eventos de pull request e da fila de merge) ou **Other** | `var-ref` com `default`, `pr` ou `other` |

O tipo de branch segue o `ref_class` que o servidor põe em cada execução. Uma execução guardada antes de o servidor conhecer esse campo é classificada no navegador pela mesma regra e, quando não se sabe qual é a branch padrão, `main`, `master` e `trunk` contam como ela. Home, Runs, Failures e Trends seguem o filtro; as páginas cujas linhas não trazem branch nem evento (Insights, Logs) o deixam de fora. O intervalo de tempo (a última hora, 6 ou 24 horas, 7, 14 ou 30 dias, ou dois momentos à sua escolha) e todas as variáveis ficam no endereço, então um link copiado reabre a mesma visão.

**Um filtro continua escolhido de uma página para a outra.** O repositório que você escolhe na Home ou em Runs é o que Queue mostra em seguida, e ele também vale na volta, até você escolher outro ou limpar o filtro. O mesmo vale para todos os outros filtros: uma página mostra os que consegue seguir, e o resto espera pela próxima página que consiga. As visões de **Tests** e de **Performance** mostram um repositório ou todos; Trends, What to change, Runners, Waste e Cost, um workflow ou todos; e Cost, um tipo de branch ou todos. Ali você escolhe um; com vários escolhidos em outra página, elas mostram todos, e o filtro diz **All**. Enquanto a resposta do que você escolheu não chega, a página mantém a anterior, apagada, e uma linha corre sob a barra do topo; se ela falhar, a página diz qual repositório não pôde ser lido e oferece tentar de novo. Uma atualização lê do GitHub os repositórios que a página mostra: os que você escolheu, ou todos os seguidos. Escolher outra organização limpa o repositório. Um link antigo, que os cita do jeito dele (`/trends?repo=acme/web&workflow=ci`, `/tests/flaky/acme/web`), ainda abre a página dele.

**Toda página tem um endereço próprio**, como `/run/acme/web/50322554217/1?tab=jobs`: primeiro o que a página mostra, depois o intervalo de tempo e as variáveis, que continuam enquanto você vai de uma página a outra. Uma ferramenta que lê os links que as pessoas mandam, como o Slack ou o Discord, vê para qual página o link leva. Um link antigo, com `#/` no meio, ainda abre a página dele.

**Sem um servidor seu**, acrescente `?demo` ao endereço de qualquer Mitoshi: ele abre uma organização de exemplo com nove repositórios e duas semanas de execuções, pull requests, falhas e custos. Nada ali consulta o GitHub.

**Visões salvas** guardam um conjunto de filtros e um intervalo de tempo com um nome. O botão **Views**, ao lado dos filtros, lista todas: escolha uma para aplicar, copie o link dela, apague ou salve o que está definido agora. Uma visão guarda os filtros da página em que foi salva (o repositório, só nas páginas da frota) e o intervalo de tempo dela. O nome tem de 1 a 40 caracteres e não se repete, e um navegador guarda no máximo 20 visões. Elas ficam só neste navegador; para compartilhar uma, copie o link dela.

**Compare to previous period** (comparar com o período anterior) é um botão no cabeçalho da página Trends de um repositório (endereço `compare=prev`). Ele põe o intervalo escolhido ao lado do intervalo de mesma duração que termina onde ele começa. Veja [Trends](#trends).

## Busca

`ctrl+k`, `cmd+k` ou `/` abre a busca por cima de qualquer página; `ctrl+k` funciona mesmo enquanto a página carrega, e nada do que você digita se perde. Ela encontra páginas e as abas delas, repositórios, workflows, execuções, pull requests, os jobs de uma execução que você abriu, os arquivos que o pull request na tela muda, configurações e ações como **Run failed jobs again** (rodar de novo os jobs que falharam), **Cancel run** (cancelar), **Follow** (seguir), **Copy link** (copiar o link) ou, para um bloco da página, **Maximise** (ampliar). Digite qualquer parte de um nome, um número (`#712`, `ci #69`), uma branch, ou cole um link do GitHub para abrir a mesma coisa aqui. As letras que combinam aparecem sublinhadas; um resultado encontrado por outro motivo, como a pessoa que iniciou uma execução, diz qual foi. Antes de você digitar, ela lista onde você esteve por último, o que está rodando e o que dá para fazer nesta página. Todas as palavras precisam combinar, então `vtc logs` encontra a aba Logs de `vtc`.

| Tecla | |
|---|---|
| `Up`, `Down`, `Home`, `End` | Andar pelos resultados |
| `Enter` | Abrir, ou fazer o que a ação diz |
| `ctrl+enter` | Abrir em uma aba nova |
| `Tab` | As outras ações do resultado marcado |
| `alt+s` | Guardar o repositório marcado como favorito, ou tirar |
| `Esc` | Fechar |

Os lugares que você abriu por último ficam só neste navegador.

## O botão direito do mouse

Um clique com o botão direito em uma execução, um job, uma etapa, uma linha do log, um teste, um pull request, um arquivo que ele muda, um workflow ou um repositório, e também em uma linha que representa um deles, como uma falha ou um insight, abre o que dá para fazer com aquilo: abrir aqui, em uma aba nova ou no GitHub, copiar o link, o nome, o comando ou as linhas que falharam, seguir, rodar de novo ou cancelar. O nome de uma página, no topo, faz o mesmo para o assunto da página. O título ou um gráfico de um bloco abre o menu daquele bloco, e um botão com uma lista embaixo abre a lista. Na tela de toque, segure por um momento; no teclado, use a tecla de menu ou `shift+F10`. O que muda alguma coisa pergunta antes, e o que o seu papel não permite diz por quê. `shift` com o botão direito abre o menu do seu navegador, e o mesmo vale para um clique com o botão direito em um texto selecionado ou em um campo. Nada existe só ali: abra a mesma coisa, ou encontre com `ctrl+k`, e a [busca](#search) lista as ações dela.

## Gráficos e blocos

Aponte para um gráfico para ler os valores, ou leve o foco até ele e use as setas; `Esc` sai. Os gráficos de uma página que cobrem o mesmo tempo mostram juntos o mesmo momento. Em um gráfico com legenda, aperte um item para tirá-lo do desenho e de novo para trazê-lo de volta.

O menu à direita do título de um bloco dá a página inteira ao bloco (**Maximise**; Escape ou **Restore** desfaz), copia os dados dele para um assistente de IA ou copia um link para ele. Um bloco com gráfico também tem:

| Item | O que você recebe |
|---|---|
| **Show as table** | Todos os valores do gráfico, uma linha por intervalo, grupo ou nome |
| **Download picture** | O gráfico como está, com título e legenda, em PNG ou SVG e nas cores do seu tema. Quem desenha é o seu navegador; nada é enviado a lugar nenhum |
| **Download CSV** | Todos os valores como números simples, com a unidade no cabeçalho e os horários em UTC |

## Ajuda e preparação

O botão **?** na barra do topo abre a ajuda à direita. Ela está em inglês, como o resto do programa.

- **Find in help** (procurar na ajuda) procura em tudo de uma vez: na ajuda da página em que você está, no glossário e em todos os guias. Pergunte com as suas palavras. Um resultado abre no lugar dele, que fica destacado por um momento, e **Results** traz a lista de volta. A [busca](#search) do produto passa a pergunta para ela com **Look for … in Help**.
- **This page** (esta página) explica a página em que você está, com cada aba de Performance e de Alerting e cada parte de Settings à parte, e leva ao capítulo que diz mais.
- **Glossary** (glossário) explica as palavras das páginas de um jeito simples, com números pequenos onde eles ajudam: uma divisão desigual, o caminho mais longo, o tempo de costume, o que é um shard.
- **Guide** mostra estes guias. Eles vêm dentro do programa e funcionam sem internet. A caixa com o nome do guia aberto lista todos por assunto, e **Chapters** (capítulos) leva a uma parte dele.

Da ajuda você também pode:

- Reabrir o **guia de preparação** (setup guide), no fim das abas. A Home mostra esse guia na primeira visita: conectar o GitHub (a origem do token, as permissões e o limite de requisições aparecem ali), seguir repositórios, adicionar o sampler a um workflow, experimentar uma execução local e conectar a sua IA. Cada passo se confere sozinho pela API; o seu progresso e a decisão de fechar o guia ficam neste navegador.
- Abrir a lista dos [atalhos do teclado](#keyboard-shortcuts), ao lado dele.
- Fazer, na Home e na página de uma execução, um **passeio** (page tour) de quatro paradas. Dá para pular a qualquer momento.

Os blocos vazios do primeiro uso dizem por que estão vazios e dão o comando ou o botão que os preenche.

## Atalhos do teclado

Aperte `?` em qualquer página para ver a lista inteira.

| Teclas | O que fazem |
|---|---|
| `ctrl+k`, `cmd+k` ou `/` | Abre a [busca](#search), que também executa ações |
| `g` e depois uma letra | Vai para uma página: `o` Home, `r` Runs, `p` Pull requests, `R` Repositories, `i` Insights, `f` Failures, `l` Logs, `t` Trends, `m` Local runs, `s` Settings |
| `[` | Recolhe ou abre o menu |
| `a` | Pergunta ao [assistente](18-ai-assistant.md), quando quem opera o servidor o ligou |

## O menu

Dez itens, em três grupos. Páginas que respondem à mesma pergunta dividem um item, e um seletor ao lado do título leva de uma à outra. Cada uma mantém o próprio endereço e o próprio nome na busca, então `queue` ou `flaky` continua encontrando a página certa.

| Item | O que mostra |
|---|---|
| **Home** | Como foram as execuções do intervalo de tempo nos seus repositórios: os números, o que precisa de atenção, qual repositório pede um olhar, e um quadro de blocos só seu. Veja [Home](#home) e [o quadro](#the-dashboard) |
| **Repositories** | O estado de cada repositório seguido, os piores primeiro, com o motivo em palavras: qual workflow quebrou a branch padrão e desde quando, ou quantas execuções falharam há pouco. A saúde é da branch padrão, e o motivo diz o nome dela. Todo o resto da linha conta as execuções de todas as branches no intervalo de tempo: quantas passaram ou falharam, quando aconteceram, com as que falharam em vermelho, quantas delas passaram, quanto tempo leva o workflow principal e se ele ficou mais lento, e a última execução com a branch dela. Quando o intervalo teve mais execuções do que essas, a linha diz quantas: as outras foram canceladas ou puladas, ainda estão rodando ou são mais antigas e não foram lidas. Os números do topo contam o que está falhando, o que precisa de atenção e o que ficou mais lento, e filtram a lista. **CSV** salva a lista como está filtrada |
| **Pull requests** | O que cada pull request aberto está esperando: uma correção, o fim das checagens, uma revisão ou só o merge. Quatro números contam cada caso e filtram a lista; cada linha dá o motivo em palavras, como foram as checagens e desde quando ele está aberto. A página de um pull request diz primeiro se dá para fazer o merge e o que está no caminho: as checagens, as revisões, a branch e os testes, e depois quanto tempo as checagens levaram e quanto custaram. Abaixo ficam as checagens, as que falharam primeiro, com as linhas do log que dizem o motivo, ao lado do assunto do pull request. Quando nada rodou no commit mais novo, a página diz por quê e abre a última execução. A aba **Pipeline** tem as execuções da branch, commit por commit, ao lado dos jobs da execução escolhida em um eixo de tempo. A aba **Tests** diz o que a mudança fez com os [testes](27-end-to-end-tests.md#what-a-change-did), execução por execução. A aba **Files** mostra o diff; acima de 1.000 linhas, só as linhas perto da tela ficam na página, então a busca do seu navegador vê só essas, e **Filter files** continua valendo para todos os nomes de arquivo. Cada arquivo tem um link próprio, que abre a aba naquele arquivo: clique com o botão direito no nome dele e escolha **Copy link**. Desligada com `features.prs: false` |
| **Runs**, CI | As execuções de workflow de todos os repositórios seguidos, ou de um só na aba Runs dele, ao vivo, as mais novas primeiro, com a duração, a tendência em relação às anteriores, os jobs prontos e os achados |
| **Runs**, Local | Os comandos registrados com [`mitoshi run`](05-local-runs.md) |
| **Failures** | Por que as execuções falham em todos os repositórios seguidos: os workflows que estão vermelhos agora, o tempo até o verde, as causas recortadas dos logs com as execuções, branches e pull requests que cada uma atinge, as falhas por dia e tipo ou por dia da semana e hora, e os jobs, etapas e testes que mais falham. Um número, uma barra ou uma hora reduz a página às execuções dele; **Runs** lista essas execuções; **CSV** salva o que está na tela |
| **Insights** | O que corrigir primeiro em todos os repositórios seguidos: o tempo e o dinheiro que dá para recuperar por semana, a economia por detector e por repositório, e cada insight em ordem do tempo que custa, com o que é novo desde a semana passada. **CSV** e **Copy all for AI** levam a lista como está filtrada. A aba Insights de um repositório tem a mesma lista só para ele; abaixo dela, uma seção Tests põe em ordem os testes mais lentos, os que mais falham e os mais instáveis, a partir dos relatórios de teste (JUnit XML, TRX, JSON do Jest e do Vitest, TAP, JSON do libtest). Veja [testes em ordem](14-concepts.md#test-ranking-from-junit-reports) |
| **Tests**, Results | Como foram as suítes de teste de todos os repositórios seguidos, ou do que você escolher, ao longo do intervalo de tempo e em qualquer linguagem: execuções e testes por resultado, duração, execuções que falharam e instáveis e o tamanho das suítes; depois as suítes e os testes que mais falham, os erros, os testes instáveis e os mais lentos, cada um com a sua lista. Os filtros por linguagem, branch, projeto, tag, sistema e autor ficam no endereço. Um teste abre o histórico dele: todos os resultados, o commit em que as falhas de agora começaram e o mesmo teste em cada projeto. Veja [ao longo do tempo](27-end-to-end-tests.md#over-time) |
| **Tests**, Flaky | Os testes que falharam e passaram no mesmo commit, na organização toda ou em um repositório: taxa de viradas, a última vez em que apareceram, o histórico de cada um e, para um admin, a quarentena. Veja [testes instáveis](14-concepts.md#flaky-tests-and-quarantine) |
| **Tests**, Speed | A partir dos tempos de teste que as execuções enviaram enquanto rodavam ([dados por teste](04-sampler-action.md#per-test-data)): os testes mais lentos (o tempo de costume deles e o tempo que os 5% mais lentos alcançam, nas últimas 10, 30 ou 100 execuções), os que têm o tempo que mais varia, os que ficaram mais lentos (a execução mais nova contra o tempo de costume das anteriores, a partir de uma vez e meia esse tempo e de 50 ms), os que mais falham e a parte de cada pacote no tempo de teste; abra uma linha para ver a duração ao longo das execuções. Para a organização ou para um repositório |
| **Tests**, Interface | Quais controles da sua interface os testes de navegador usam, ao longo do tempo e por workflow, as telas menos cobertas e as regras de acessibilidade que voltam a falhar. Veja [interface e acessibilidade](30-interface-and-accessibility.md#over-time) |
| **Performance**, What to change | As mudanças nos arquivos de workflow que mais economizam espera, cada uma com a sua economia, e um mapa de para onde vai o tempo de máquina. Veja [o que mudar](28-tuning.md) |
| **Performance**, Trends | Quanto tempo os workflows levam, com que frequência dão certo, o que mudou em relação ao período anterior e desde quando. Veja [Trends](#trends) |
| **Performance**, Queue | Quanto tempo os jobs esperam por um runner, quando esperam e quantos runners bastariam. Veja [Queue](#queue) |
| **Performance**, Runners, Caches e Waste | O runner que serve para cada job, o que os caches e os artefatos guardam e se um cache compensa, e o tempo de máquina que não serviu para nada. Veja [o que mudar](28-tuning.md#runners) |
| **Performance**, Cost | Os minutos cobrados e o dinheiro por repositório, workflow e classe de runner, de todas as execuções ou das de um repositório, workflow e tipo de branch. Veja [custo de CI](25-ci-cost.md) |
| **Performance**, Delivery | Com que frequência as mudanças chegam a quem usa, quanto tempo levam e com que frequência um deploy dá errado. Veja [entregas](29-delivery.md) |
| **Logs** | Busca nos logs dos jobs de todos os repositórios seguidos, por texto e por `repo`, `workflow`, `job`, `step`, `level`, `run`. A página abre com as linhas de erro mais novas; apague a consulta para ver todas as linhas. Tem um histograma ao longo do tempo com a parte de erros e os valores mais frequentes de cada campo: clique em um para acrescentar ou tirar. **Repeated** junta as linhas carregadas que dizem a mesma coisa, sejam quais forem os números, horários e ids. Abra uma linha para ler as cinco antes e as cinco depois dela no log; **Open in Jobs** continua dali. Exemplo de consulta: `job:build -level:info step:"Run tests" timeout`. A busca nunca baixa um log: ela diz quantos jobs cobre, e **Read** busca as próximas dez execuções que falharam. Desligada com `features.logs: false` |
| **Alerting** | As regras e os detectores, os destinos dos avisos, e o que os dois fizeram há pouco. Veja [avisos e configurações](#alerting-and-settings) |

**Runs** e **Failures** trazem um número: as execuções em andamento e as falhas das últimas 24 horas. Nada mais no menu tem isso.

## Home

Uma aba para cada pergunta. Os números são os do intervalo de tempo, de todos os repositórios seguidos ou do que você escolher.

| Aba | O que mostra |
|---|---|
| **Overview** | Os números do intervalo de tempo: execuções, taxa de falha, duração de costume, tempo de espera e custo; e os da branch padrão: taxa de sucesso, se está verde ou vermelha agora, tempo até o verde e execuções em andamento. **Needs attention** (precisa de atenção) tem uma linha para cada workflow e branch que continua falhando, com quantas execuções seguidas falharam e desde quando, e depois o que voltou a passar. Depois vêm as execuções por resultado. Uma nota diz até onde vai a exportação para Grafana e OTLP, quando ela está ligada |
| **Trends** | As execuções por resultado, a taxa de falha, a duração (a de costume, com uma faixa até as 5% mais lentas) e o tempo de espera, ao longo do tempo |
| **Health** | Os repositórios que pedem um olhar, primeiro o que está falhando e tantos quantos couberem; quais são lentos e falham muito; e os workflows mais lentos |
| **Breakdown** | Como terminaram as execuções de cada workflow, como as durações se distribuem e as horas da semana em que as execuções começam (a partir de um intervalo de uma semana e 50 execuções) |
| **Dashboard** | Um quadro de blocos que você mesmo arruma. Veja [o quadro](#the-dashboard) |
| **Extensions** | Os blocos que as [extensões](31-extensions.md) acrescentam à Home. A aba aparece enquanto alguma delas faz isso |

## O quadro

**Dashboard**, uma aba da Home, é um quadro de blocos que sempre preenche a janela. Puxe a linha entre dois blocos para dividir o espaço de outro jeito, amplie um bloco (Escape traz os outros de volta) ou reduza-o a uma barra. Um clique duplo na linha dá o mesmo espaço aos dois blocos ao lado dela.

Uma fileira que só tem números tem apenas a altura de que eles precisam, e o resto fica para as listas e os gráficos abaixo dela. Puxe a linha para dar outra altura; um clique duplo na linha traz a primeira de volta.

### Deixe-o do seu jeito

**Edit** abre o quadro para mudanças:

- **Add a panel** abre uma galeria com mais de 100 blocos, todos os das páginas da frota e os das extensões, cada um com o que mostra agora.
- Arraste um bloco para o lado de outro ou para uma borda, ou mova-o com as setas e mude o tamanho com Shift e uma seta.
- O menu de um bloco o prende a um repositório, duplica ou remove. Um filtro riscado no título de um bloco diz qual filtro da página ele não segue.
- Ctrl Z desfaz, **Save** guarda o quadro na sua conta e **Back to the default**, atrás dos três pontos, volta ao que todos recebem.

O que você mudou e não salvou fica neste navegador, mesmo quando você sai da página.

### Vários quadros

Você pode ter até doze quadros, cada um com um nome: a aba tem o nome do quadro aberto, e mais um clique nela lista os outros, começa um novo e copia, renomeia ou apaga este. Cada um tem um endereço próprio (`/?tab=dashboard&board=release-week`), e `/?tab=dashboard` abre o último que você abriu.

### Dê o quadro a outras pessoas

- **Copy link**, na mesma lista, dá um endereço que abre este quadro para outra pessoa, com os dados que ela pode ver; ela pode olhar e editar uma cópia.
- **Copy as configuration** dá a quem opera o servidor o texto que faz dele o quadro com que todos começam.
- Em um servidor com contas, a mesma lista traz os quadros que todos veem: um maintainer ou um administrador acrescenta um dos dele com **Share with everybody** (dividir com todos), muda-o para todos com **Save for all** e o recolhe com **Stop sharing**; as outras pessoas o leem ou editam uma cópia delas. Um bloco sobre um repositório que você não pode ver diz isso e não cita o nome.

### O primeiro

O primeiro começa como quem opera o servidor o montou em `dashboard.panels` ([configuração](08-configuration.md#dashboard-and-features)) ou, sem isso, com a taxa de falha, o tempo de espera, o custo, o que falha agora, os workflows mais lentos e os pull requests abertos.

## Uma execução

Abra uma execução em Runs. O cabeçalho mostra o título, o workflow, a branch, o tempo decorrido e a previsão de término. São sete abas; as visões da pipeline e dos jobs são um seletor no fim das abas, e cada uma tem o próprio endereço:

| Aba | Conteúdo |
|---|---|
| **Summary** | Quanto tempo a execução levou e quanto uma execução dessas costuma levar, quanto os jobs dela esperaram por uma máquina, o tempo de todas as máquinas somado e o custo (preço de tabela do runner do GitHub, arredondado para cima por job); com medições, quanto as máquinas trabalharam: CPU, memória, espera pelo disco e pressão. **What took the time** (o que levou o tempo) mostra os jobs que rodaram um depois do outro até a execução terminar, cada um com a espera, a etapa mais longa e o tempo de costume dele. **What to fix first** (o que corrigir primeiro) começa pelo que quebrou a execução e segue com o que a deixaria mais rápida ou mais barata; uma linha abre a falha ou o insight |
| **Pipeline**, Canvas | Cada job é uma caixa com o estado, o nome, a duração e uma faixa: as etapas, cada uma com a largura da sua parte do tempo e a cor daquilo em que o tempo foi gasto. O seu trabalho é azul, a preparação é cinza, o que veio do cache é verde-azulado e o que não estava no cache é laranja, uma falha é vermelha; a legenda dá nome ao que está na tela, e o botão **Cache hit** dela liga a cor do que veio do cache. Uma matriz é uma caixa com uma linha para cada job; uma com mais de 16 jobs mostra só os que falharam, e o botão com o número dela mostra todos. As linhas vão até os jobs que esperam por outro, o caminho mais longo em um cinza mais forte; passar o mouse em uma caixa acende o que vem antes e depois dela. A caixa diz quantos caches foram aproveitados ou não e quanto tempo o job esperou por um runner. Um job que esta tentativa não rodou de novo fica tão apagado quanto um que foi pulado e diz quanto tempo levou e em qual tentativa. Clique em uma caixa para ver à direita as etapas, os logs e os achados dela, ou em um pedaço da faixa para ver o log daquela etapa |
| **Pipeline**, Timeline | Os mesmos jobs e cores em um único eixo de tempo, com o caminho mais longo marcado por uma linha. A espera por um runner é uma linha fina antes da barra, que **Waiting time** desliga. Uma matriz é uma linha com um traço para cada job até você abri-la, e um job se abre nas suas etapas. Uma execução em andamento vai sendo preenchida no lugar. Clique em uma barra para abrir a etapa dela, ou em uma linha para abrir o job. `↑` `↓` andam entre as linhas, `→` e `←` abrem e fecham, `Enter` abre o job e `Esc` fecha. O job escolhido e as matrizes abertas ficam no endereço |
| **Jobs**, List | A lista de jobs à esquerda; à direita, as etapas com a duração, a porcentagem do job, o andamento, a diferença em relação ao histórico, a marca de saturação e, com medições, o que cada etapa usou. Quando só alguns jobs rodaram de novo, a lista traz os jobs que esta tentativa rodou, e os outros ficam abaixo deles em **From attempt 1, not run again** (da tentativa 1, não rodaram de novo), com o resultado e o tempo que levaram lá. Os números, o caminho mais longo e a linha do tempo da execução falam só dos jobs que rodaram nesta tentativa |
| **Jobs**, Split jobs | Só para um job que foi dividido em partes que rodam lado a lado, cada uma em uma máquina própria (shards). Cada job diz qual parte o segurou e quanto antes ele terminaria com uma divisão igual; abaixo ficam as partes dele em um único eixo de tempo, com a média delas em uma linha tracejada. O job que mais perde vem primeiro. Jobs são partes de um mesmo job quando os números deles contam para cima: `test (1)` e `test (2)`, ou `test (1, 4)`, ou `test (1/4)`. `test (20)` e `test (22)` são um job com outras configurações e não têm essa visão |
| **Jobs**, Workflow file | O YAML do workflow no commit que a execução usou |
| **Failures** | As falhas recortadas dos logs dos jobs, com uma dica para cada uma, os problemas de entrega e o log inteiro do job que falhou; escolher uma falha leva até a linha dela no log |
| **Insights** | O que o Mitoshi notou, do mais grave ao mais leve (critical, high, medium, low, info). O achado que você escolhe fica ao lado da lista, com os números dele, com o que eles são comparados e o que fazer a respeito. Abaixo da lista está o que não pôde ser conferido, e por quê |
| **Tests** | Os testes da execução, a partir dos relatórios que ela enviou em qualquer linguagem, o que os jobs contaram dos testes deles e o que os testes de navegador usaram da [interface e da acessibilidade dela](30-interface-and-accessibility.md#in-a-run). Veja [os testes de uma execução](#tests-of-a-run) |
| **Compare** | Só para uma execução que rodou de novo: **Compare**, no cabeçalho ao lado da lista de tentativas, abre a comparação. O que a outra tentativa mudou com o mesmo código, primeiro em palavras (se as duas passaram, quanto antes ela terminou, quanto disso era espera por uma máquina), depois cada job com uma barra para cada tentativa em uma única escala, a maior mudança primeiro. Um job que passou em só uma das duas leva a marca **Flaky** (instável). Abra um job para ver as etapas |
| **Artifacts** | Os arquivos que a execução guardou, com o tamanho e quando o GitHub os apaga. **Download** abre o arquivo no GitHub, que pede a sua conta de lá |

### Zoom na pipeline

O canvas e a linha do tempo têm as mesmas ferramentas no alto à direita: afastar, aproximar e **Show everything** (mostrar tudo), com as teclas `-`, `+` e `0`. `Ctrl` ou `Cmd` com a roda do mouse e o gesto de pinça dão zoom onde está o ponteiro; arrastar move o desenho.

O canvas abre com a execução inteira à vista enquanto dá para ler todos os nomes: da esquerda para a direita, ou de cima para baixo onde só assim cabe. Uma execução grande demais para isso abre em um tamanho que você consegue ler, no primeiro job que falhou; **Show everything** então mostra tudo, e apertar de novo volta.

A linha do tempo dá zoom nas duas direções de uma vez. Mais perto, o tempo fica mais largo, até segundos, e as linhas mais altas, até as barras trazerem os nomes das etapas. Mais longe, as linhas ficam mais baixas, primeiro com um nome menor, depois com uma marca do estado. **Show everything** põe a execução inteira em uma tela, para você ver de uma vez o que roda em paralelo e o que espera na fila; apertar de novo volta a 100%.

### Insights: agora e ideal

Um achado diz o que aconteceu, com o que isso é comparado e o que fazer primeiro. Exemplos: a parte mais lenta de um job dividido com a divisão igual (PAR001), uma etapa com o tempo de costume dela (REG001), a preparação das ferramentas com o job inteiro (SET001), o processador com o limite de 90% (RES002). A economia estimada é o tempo ou o custo que você recuperaria se corrigisse o achado; quando ela não é conhecida, o campo fica em branco. O catálogo está em [detectores](09-detectors-and-diagnosis.md).

### Os testes de uma execução

Quando algo falhou, a aba abre em **Causes**: um item por erro diferente, com os testes que ele quebrou e se cada falha é nova (o resultado anterior mais novo na branch de base passou) ou já conhecida. **Specs** e **Tests** listam tudo, o pior primeiro; a primeira se chama Packages, Classes ou Files quando a ferramenta trabalha assim. **Timeline** desenha uma faixa por worker, o processo que roda os testes, com o tempo parado, as falhas e as três barras mais lentas marcadas. **Compare** diz [o que a mudança fez](27-end-to-end-tests.md#what-a-change-did): os testes que ela quebrou, consertou, acrescentou e tirou em relação à branch de base. Os filtros de resultado, projeto, spec, tag e texto ficam no endereço, então um link copiado reabre a mesma lista.

Uma execução com várias ferramentas, como Playwright, Go e pytest, abre com todas juntas; o seletor acima dos números mostra uma só, com as palavras dela.

Abra um teste para ver cada tentativa com o erro e o código, as etapas com os tempos, as capturas de tela e o vídeo, e o trace. **Replay** [percorre a gravação](27-end-to-end-tests.md#replay-a-test) de uma tentativa, com a página como ela estava em cada etapa. Uma checagem visual, do Playwright ou de [um plugin do Cypress](27-end-to-end-tests.md#compare-screenshots-in-cypress), compara a imagem esperada com a que apareceu, lado a lado, com um controle deslizante ou como diferença. `j` e `k` vão para a próxima falha e para a anterior, e **Test history** abre todos os resultados daquele teste.

**Results for AI**, no cabeçalho de uma execução, copia a análise inteira em JSON, com as causas dos testes que falharam. **Copy failures for AI** copia a execução, cada erro diferente e os testes que ele quebrou como um só pedido para um agente de código; **Copy for AI**, na página de um teste, acrescenta as tentativas dele, o último erro com o código e a etapa que falhou. O pedido diz que o texto vindo do CI é dado, e não instrução.

Um shard que não deixou relatório é citado acima dos resultados, e um fato que o relatório não tem aparece como "not available", nunca como zero. Erros, etapas e mídia precisam da permissão `export`.

### Seguir uma execução

**Follow**, no cabeçalho de uma execução em andamento, deixa a execução no menu em **Following** e avisa quando ela termina: em qualquer página do painel em que você esteja e nos lugares que você ligar ali ao lado. Uma notificação do navegador é um deles; os outros são os [destinos](21-alerting.md#destinations) do servidor (`sinks` no arquivo de configuração), como Slack e Teams. A mensagem diz como a execução terminou, quanto tempo levou, quantos jobs falharam e qual foi o primeiro, com um link para a execução aqui e no GitHub.

O servidor olha sozinho uma execução seguida, mesmo quando nenhuma página está aberta e mesmo quando ele só lê o GitHub sob demanda. Ele pergunta só sobre aquela execução, a cada 15 segundos, mais vezes perto do fim previsto e menos vezes quando resta pouco das requisições que o GitHub permite. Uma resposta sem novidade não conta para esse limite, e uma página que mostra a execução usa a mesma leitura. Quando nada mais pode ser perguntado, o menu diz até quando.

Você pode seguir 20 execuções ao mesmo tempo. Uma execução fica na lista por um dia depois do fim, ou até você tirá-la; quando alguém a roda de novo, a nova tentativa também é seguida. O que você segue é só seu e continua depois que o servidor reinicia.

### Logs

`GET /api/run/logs` entrega o log de um job concluído (sem os códigos de cor ANSI, no máximo 5 MB, com o fim preservado quando é maior). Um job que ainda roda responde `not_ready` (409); o painel mostra o que o job está fazendo e confere de novo sozinho.

## Mais páginas

### Testes ao vivo

Em uma execução, abra um job e escolha a aba **Tests** dele: as funções de teste que estão rodando agora, cada uma com o próprio cronômetro (as pausadas ficam paradas), um resumo (prontas, total, falhas, puladas, a mais lenta até agora) e os testes concluídos em ordem dos mais lentos, dos mais novos ou dos que falharam; uma falha se abre na saída dela. O bloco rola dentro de uma caixa de tamanho fixo e mostra 100 linhas por vez. Ele se atualiza ao vivo. Uma execução concluída mostra os resultados guardados.

### Queue

**Performance**, Queue (endereço `/queue`) diz quanto tempo os jobs de todos os repositórios seguidos esperam por um runner e quantas máquinas bastariam. O filtro **Repository** limita a um só; a página nunca abre um repositório por conta própria.

| Bloco | Mostra |
|---|---|
| **Wait for a runner** | Uma linha para cada runner: os jobs dele, a espera de costume, a espera a que chegam os 5% mais lentos e de quantas máquinas a mais ele precisa. A célula fica vazia quando o runner tem poucos jobs para dizer. O seletor mostra a espera por repositório |
| O runner que você escolheu | Quanto tempo os jobs dele esperaram e depois rodaram, quantos rodaram e esperaram ao longo do tempo, e a espera com menos ou mais máquinas |
| **When jobs wait** | A espera em cada hora da semana, no fuso horário das suas configurações de tela: os 5% mais lentos, a espera de costume ou o número de jobs |

Escolha uma linha para ler sobre aquele runner. Em **Wait of the slowest 5% by number of machines**, escolha quanto tempo 95 de cada 100 jobs podem esperar, e o bloco diz quantas máquinas teriam cumprido isso. A conta usa os jobs do intervalo, na ordem em que chegaram. Um runner com menos de 10 jobs não tem resposta. Com esperas menores, as pessoas podem iniciar mais jobs, então leia o número como o mínimo de que você precisa.

Todos os blocos contam os mesmos jobs. Quando um intervalo tem mais de 150 execuções, são lidas as 100 mais novas e 50 das outras, espalhadas pelo resto do intervalo; a lista diz isso ("Read from 150 of 308 runs", lido de 150 das 308 execuções). Os jobs que rodaram e esperaram ao longo do tempo, e a espera com outros números de máquinas, começam então no momento a partir do qual não falta nenhuma execução.

### Trends

**Uma só taxa de falha, uma só taxa de sucesso.** Em todas as páginas, a taxa de falha é a parte das execuções que falharam entre as que passaram ou falharam, e a taxa de sucesso é o resto. As canceladas e as puladas não contam em nenhuma das duas, e a linha abaixo do número diz de quantas execuções ele é ("26 of 39 runs", 26 de 39 execuções). O número de execuções terminadas, ao lado, conta também essas.

**Uma só duração de costume.** Em todas as páginas, a duração de costume é a do meio entre as execuções que passaram ou falharam na primeira tentativa: metade delas levou esse tempo ou menos. As canceladas e as puladas não contam, porque não dizem nada sobre quanto tempo o trabalho leva. Uma execução iniciada de novo também não conta, porque muitas vezes repete só alguns dos seus jobs.

**Para todos os repositórios.** **Performance**, Trends (endereço `/trends`) responde pela frota. Quatro números ficam ao lado do período anterior: a duração de costume, a duração a que chegam os 5% mais lentos, a taxa de sucesso e as execuções concluídas. **Over time** desenha a duração, as execuções por resultado ou a taxa de sucesso. **What changed** lista os workflows que ficaram mais lentos ou mais rápidos e desde qual execução, e cada workflow e repositório contra o próprio período anterior. Os filtros limitam a página a um repositório, a um workflow em todos os repositórios ou a um workflow de um repositório. Uma marca no gráfico de duração é o momento em que um workflow ficou mais lento ou mais rápido: [como uma mudança é encontrada](28-tuning.md#when-a-workflow-got-slower).

**Para um repositório.** Trends também é uma aba de um repositório aberto. Os números acima mostram execuções, taxa de falha, duração de costume, tempo de espera e custo, e depois a branch padrão, o tempo até o verde e as execuções em andamento. Um botão no cabeçalho os compara com o período anterior. Uma barra abaixo dos números troca entre cinco visões:

| Visão | O que mostra |
|---|---|
| **Charts** | Execuções, duração (a de costume e a que os 5% mais lentos alcançam), taxa de falha, tempo de espera e custo por intervalo. Com a comparação ligada, uma linha pontilhada traz o período anterior nos mesmos intervalos, nos gráficos de execuções, duração e taxa de falha |
| **Workflows** | Os workflows que costumam demorar mais, com o tempo que os 5% mais lentos alcançam e a mudança entre a metade mais velha e a mais nova das execuções deles |
| **Health** | **Default-branch health**: a taxa de sucesso da branch padrão, se ela está verde ou vermelha agora e desde quando, os períodos vermelhos e o tempo até o verde. **Flaky runs**: a taxa de instabilidade, os pull requests atingidos, os minutos repetidos e os workflows mais instáveis. **Waste**: as execuções canceladas e os minutos delas, as puladas (não custam nada) e o tempo gasto em rodar de novo |
| **Jobs** | Os jobs mais lentos (tempo de costume, o tempo que os 5% mais lentos alcançam, espera de costume, taxa de falha, minutos cobrados) e os runners (jobs, tempo de máquina, minutos cobrados, custo, espera de costume), com uma linha que diz quantas das execuções concluídas mais novas foram lidas |
| **Queue** | Os blocos de [Queue](#queue) para este repositório: a espera de cada runner, os jobs que rodaram e esperaram, e quando os jobs esperam |

Cada bloco diz quantas execuções contou. O servidor guarda só as execuções mais novas de cada repositório, então um número tirado da lista de execuções cobre no máximo essas; um bloco com poucas execuções diz isso, em vez de mostrar um zero. Os jobs e os runners vêm de `GET /api/stats` ([API](11-api.md)), que lê um número limitado das execuções concluídas mais novas; ele filtra por workflow e tipo de branch, mas não por branch, evento ou autor, e a página avisa quando um filtro fica de fora. A visão da fila vem de `GET /api/queue` e `GET /api/queue/plan`.

**A comparação.** O período anterior é o intervalo de mesma duração que termina onde o escolhido começa. Os números ganham então uma seta e uma porcentagem com sinal (uma taxa de falha, uma duração, um tempo de espera ou um custo menor conta como melhor; o número de execuções é neutro). A comparação só aparece quando os dois períodos têm pelo menos 5 execuções concluídas e o histórico do servidor vai além do início do período anterior; senão, uma linha abaixo dos números diz por que ela está desligada. Ela não existe com os dados de exemplo da demo.

**Grafana e OTLP.** Quando o servidor exporta métricas, uma nota em Trends (e na Home) diz quando a exportação começou a contar: os gráficos do Grafana e do OTLP incluem as execuções que terminaram desde então, e as que terminaram antes estão no painel, mas não neles. Com um endereço do Grafana configurado, **Open in Grafana**, em Trends, abre o quadro com o mesmo repositório, workflows e tipo de branch (`var-org`, `var-repo`, `var-workflow`, `var-ref_class`) e o mesmo intervalo (`from`, `to`). Veja [exportar](../EXPORT.md).

### As outras visões de Performance

**Performance** abre em **What to change**. As visões ao lado ficam em uma linha; o repositório e o workflow que você escolheu continuam escolhidos quando você vai de uma à outra. Estas têm guias próprios:

| Visão | Responde |
|---|---|
| [O que mudar](28-tuning.md) (`/tuning`) | A próxima mudança a fazer, com o que ela economiza, e para onde vai o tempo |
| [Runners](28-tuning.md#runners) (`/tuning?tab=runners`) | O processador e a memória que cada job usou, e o runner que serve para ele |
| [Caches](28-tuning.md#caches) (`/tuning?tab=storage`) | O que os caches e os artefatos guardam, e se um cache compensa |
| [Waste](28-tuning.md#waste) (`/tuning?tab=waste`) | O tempo de máquina que não serviu para nada, e por quê |
| [Custo](25-ci-cost.md) (`/cost`) | Quanto as execuções custam por dia, quanto o mês vai custar e o que foi pago por nada |
| [Entregas](29-delivery.md) (`/delivery`) | Com que frequência as mudanças chegam a quem usa, quanto tempo levam e com que frequência um deploy dá errado |

## O cartão de um link

Um link para uma execução que você manda no Discord, Slack, WhatsApp, Telegram, Teams ou X abre ali como um cartão. A imagem dele é um cartaz da execução: o resultado, o título, o tempo e a linha do tempo dos jobs dela. Ao lado ficam o título, a branch, o repositório e os jobs que falharam, e a faixa do Discord tem a cor do resultado.

| Um link para | Mostra |
|---|---|
| Uma execução | O resultado e a linha do tempo dela |
| Um pull request | Se o merge foi feito ou se ele foi fechado e, senão, o resultado das checagens, com a linha do tempo do que rodou no commit mais novo. Os tempos em que nada rodou ficam de fora |
| Um repositório, em qualquer aba | A saúde na branch padrão, a parte das execuções que passaram em 7 dias e os tempos das últimas 20 |
| Qualquer outra página | O cartão geral, que só diz o que é o Mitoshi |

O robô de um chat lê o link sem login, e todo mundo no chat vê o cartão. Por isso um cartão só mostra uma execução, um pull request ou um repositório onde ninguém precisa de login para ler:

| Servidor | O link mostra |
|---|---|
| `mitoshi serve` que qualquer pessoa que chega até ele pode ler, atrás de um túnel, por exemplo | O próprio cartão, quando o servidor segue o repositório |
| `mitoshi serve` que pede o [endereço de uma só vez](07-auth-and-access.md#sharing-a-local-server) | O cartão geral |
| Um [servidor do time](06-team-server.md) | O cartão geral, também para um repositório público |

O que não pode ser lido, não existe ou o servidor não conhece dá o mesmo cartão geral.

- **De que ele é feito.** Só do que o servidor já tem: um cartão nunca consulta o GitHub. Uma execução que ninguém abriu aqui ainda mostra os tempos das execuções anteriores no lugar dos jobs, e uma execução antiga ou um pull request que não está em nenhuma lista tem o cartão geral até alguém abrir.
- **Enquanto uma execução está em andamento**, o cartão diz isso. O chat guarda o cartão que leu, então uma mensagem antiga não muda quando a execução termina ou o merge do pull request é feito; mande o link de novo para ver o resultado.
- **Atrás de um túnel ou de um proxy**, a imagem precisa de um endereço a que o chat consiga chegar. Um servidor do time o tira de `public_url`. O `mitoshi serve` o tira de `X-Forwarded-Host` e `X-Forwarded-Proto`, em que só acredita quando vêm de um proxy na mesma máquina; sem eles, a imagem aponta para o endereço que o proxy pediu.
- **Para desligar os cartões**, defina [`features: { cards: false }`](../CONFIG.md#dashboard-and-features). Os links mostram então o nome do aplicativo e mais nada.

O que uma pessoa de fora pode e não pode descobrir por um cartão está em [segurança](12-security-and-verification.md#the-card-of-a-link).

## Avisos e configurações

| Página | O que mostra |
|---|---|
| **Alerting** | Três abas: **Rules** (as suas regras, as das extensões e cada detector, cada um com um botão de ligar e quantas das últimas execuções ele marca), **Destinations** (destinos: os lugares que ficam sabendo de uma execução, cada um com a última mensagem, o servidor do endereço e um teste) e **Lately** (quais regras dispararam e quais mensagens foram enviadas). O que você clica abre ao lado da lista; as regras, os destinos e os números de um detector são mudados ali e valem na hora. Veja [avisos](21-alerting.md) |
| **Settings** | Quatro abas, cada uma com um seletor entre as páginas dela: **General** (repositórios, tela, servidor), **Detection** (detectores e, para administradores, os preços de CI), **Connections** (tokens, integrações e, para administradores, organizações e extensões) e, para administradores, **Security** (acesso, política, registro de auditoria, conformidade). Quando quem opera o servidor ligou o assistente, os administradores também têm **Assistant**. Veja [configurações](23-settings.md) |

Toda página de Settings tem um endereço próprio, como `/settings/integrations` e `/settings/audit`. Os endereços antigos `/integrations` e `/admin/...` ainda abrem a página certa e mantêm a consulta. **Integrations** diz, de cada repositório, como as execuções dele são lidas e quantas requisições ao GitHub isso custa ([fontes de dados](22-data-sources.md)). Security só aparece para quem as regras deixam administrar. Veja [login e acesso](07-auth-and-access.md).

## Atualização ao vivo

O painel acompanha os eventos do servidor: as listas e a execução aberta se atualizam à medida que chegam novidades do GitHub ou do sampler. Uma faixa avisa quando a conexão cai.
