# Conceitos

<!-- description: As palavras que o Mitoshi usa, da execução e do achado ao teste instável e ao tempo até o verde, e o que cada número conta. -->

As palavras que o Mitoshi usa, na ordem em que uma execução as produz: primeiro em palavras simples, depois o nome que um especialista procuraria. Uma palavra quer dizer a mesma coisa no painel, no JSON, no terminal e nas ferramentas MCP. Para ver uma palavra por vez, abra a ajuda (**Help**) no painel e escolha **Glossary**.

## Execução, job e etapa

| Palavra | O que é |
|---|---|
| **Execução** (run) | Um workflow que começa uma vez no GitHub Actions. Rodar de novo cria uma nova **tentativa** (attempt) da mesma execução, com o mesmo número e o mesmo código. A execução traz o workflow, o evento, a branch, o commit, o título e quem a iniciou |
| **Job** | Uma parte da execução, em uma máquina só dela (um runner). Os jobs rodam lado a lado, a não ser quando um precisa de outro (`needs`). Um job traz o status, o resultado, o rótulo da máquina que ele pede, o tempo limite, quando tem um, e as etapas |
| **Etapa** (step) | Uma coisa que o job faz, como baixar o código ou rodar os testes. As etapas vêm uma depois da outra. Cada uma traz o número, o nome, o status, o resultado, o início e o fim |
| **Grupo** (group) | Jobs que são um job só, iniciado várias vezes com valores diferentes (uma matriz). Quando eles dividem um mesmo trabalho, como os testes, cada um faz uma parte dele (um shard) |

**Status** é onde uma execução está: na fila, em andamento ou concluída. **Conclusão** (conclusion) é como ela terminou: sucesso, falha, cancelada e assim por diante. Uma execução em andamento ainda não tem conclusão.

A partir disso o Mitoshi calcula quanto tempo cada job e cada etapa levou, que parte do job uma etapa ocupou, até onde chegou a etapa que está rodando e se ela foi mais lenta que [de costume](#usual-time-and-slowest-runs). Para ver tudo isso, abra uma execução no [painel](03-the-portal.md#a-run).

## Duração, tempo de espera e tempo de máquina

Uma execução tem três tempos. Eles têm estes nomes em toda parte: no painel, nos relatórios, na linha de comando e nas ferramentas MCP.

| Número | O que é | Campo |
|---|---|---|
| **Duration** (duração) | Quanto tempo alguém espera pela execução: de quando o primeiro job dela entra na fila até o último job terminar | `wall_s` |
| **Waiting time** (tempo de espera) | Quanto tempo os jobs esperaram por uma máquina livre antes de começar. A coluna de uma tabela diz **Waited** | `queue_s` |
| **Machine time** (tempo de máquina) | O tempo de todas as máquinas somado, que é o que uma conta cobra | `runner_s` |

Três jobs de 4 minutos, lado a lado, dão 4 minutos de duração e 12 minutos de tempo de máquina. Quando só há duas máquinas livres, o terceiro job espera 4 minutos: a duração passa a 8 minutos, e o tempo de máquina continua em 12.

Por isso cada tempo tem o seu próprio remédio. Mais máquinas encurtam o tempo de espera. Um [caminho mais longo](#longest-path-and-uneven-split) mais curto encurta a duração. Menos trabalho, ou o mesmo trabalho feito uma vez só, diminui o tempo de máquina.

## Caminho mais longo e divisão desigual

O **caminho mais longo** (longest path, também chamado de caminho crítico) são os jobs que rodaram um depois do outro até a execução terminar. Só eles decidem quando ela termina. Um build leva 3 minutos, depois os testes levam 8, e um lint de 2 minutos roda ao lado deles: a execução leva 11 minutos, e um lint mais rápido não muda nada. O Mitoshi lê o caminho pelo relógio, do fim para o começo: o job que terminou por último, depois o último que terminou antes de ele começar, e assim por diante. Comece por deixar mais rápido o job mais demorado do caminho.

Uma **divisão desigual** (shard imbalance) é quando várias máquinas dividem um mesmo trabalho e uma delas fica com muito mais. Três máquinas levam 2, 2 e 6 minutos: a execução espera pelos 6, embora uma divisão igual terminasse em 3m 20s. Divida o trabalho pelo tempo que ele leva, e não pelo número de arquivos.

## Tempo de costume e execuções mais lentas

O **tempo de costume** (usual time, a mediana, `p50`) é o do meio quando você põe os tempos em ordem. De 4, 5, 5, 6 e 20 minutos, é 5. Uma execução muito lenta não mexe nele; uma média diria 8. Uma execução é comparada com as 10 últimas que deram certo no mesmo workflow e na mesma branch, e com menos de 5 não há com o que comparar. Em uma página com um intervalo de tempo, ele é o do meio entre as execuções daquele intervalo que passaram ou falharam na primeira tentativa.

As **5% mais lentas** (slowest 5%, o percentil 95, `p95`) começam no tempo que 95 de cada 100 execuções não passaram. Quando ele diz 14 minutos e o tempo de costume é 5, quase todo mundo espera uns 5 minutos, e uma pessoa em cada vinte espera 14 ou mais.

## Medições

Uma **medição** (sample) é uma leitura da máquina enquanto um job roda. O [sampler](04-sampler-action.md), um programa pequeno que você acrescenta ao job, faz uma a cada 2 segundos: quanto o processador, a memória, o disco e a rede estão ocupados, quanto tempo o trabalho teve de esperar por eles (pressão), os processos mais pesados e, nas ferramentas de teste que ele conhece, até onde os testes chegaram. O que um sistema não consegue dizer é anotado como não disponível, e não como zero.

Sem medições, o Mitoshi sabe quanto tempo tudo levou. Com elas, ele também consegue dizer por quê: o processador estava no limite, a memória estava quase cheia, ou a etapa esperou pelo disco. Um detector que precisa de medições e não encontra nenhuma aparece em `coverage.skipped`, para que uma execução que ninguém mediu não pareça saudável.

## Achados e insights

Um **achado** (finding) é algo que um detector notou em uma execução, por exemplo um job que chegou perto do tempo limite. O painel também o chama de **insight**. Ele diz:

- o que está errado (`title`), o que aconteceu (`happened`) e onde (`target`: um job, uma etapa ou a execução), com os números que o sustentam (`evidence`) e com o que eles foram comparados (`vs`);
- se é grave (`severity`: critical, high, medium, low ou info, do mais grave ao mais leve) e quanta certeza o Mitoshi tem (`confidence`: high, medium ou low);
- quanto tempo você poderia recuperar (`savings`), que é uma estimativa e não uma promessa, e o que fazer primeiro (`action`). O Mitoshi nunca faz isso por você.

A aba Insights de uma execução lista os achados dela, os piores primeiro; a página Insights tem os de todas as execuções em uma lista só. Enquanto uma execução está em andamento, um achado pode ser `provisional` (provisório): ele pode mudar até ela terminar. Os nomes, os títulos e as linhas de log que vêm do seu CI ficam à parte dentro de um achado, em `untrusted`. Cada detector, com o seu id, como `PAR001`, está em [detectores e diagnóstico](09-detectors-and-diagnosis.md).

## Falhas

Uma **falha** não é um achado. É a parte do log de um job que falhou que diz o que quebrou: o tipo (teste, lint, build, tempo esgotado, infraestrutura, dependência, permissão, gate ou desconhecido), um título, o arquivo e a linha quando o log os diz, as próprias linhas e uma dica. Um job do tipo `gate` não quebrou nada: ele só informa o resultado de outros jobs. A aba Failures mostra as falhas, e os achados `FAIL` são feitos a partir delas. Veja [diagnóstico](09-detectors-and-diagnosis.md#diagnosis).

## Branch padrão, pull requests e tipo de branch

Toda execução tem um **tipo de branch** (`ref_class`):

| Tipo | Quais execuções |
|---|---|
| **Default branch** | As da branch padrão do repositório e as agendadas |
| **Pull request** | As que começaram com um evento `pull_request`, `pull_request_target`, `pull_request_review`, `pull_request_review_comment` ou `merge_group`, seja qual for a branch |
| **Other** | Todo o resto: branches de trabalho enviadas sem pull request, branches de versão, tags |

Quem decide primeiro é o evento. Um pull request para a branch padrão conta como pull request, e o push que faz o merge dele conta como branch padrão. A branch padrão é a que o GitHub informa para o repositório; quando não dá para saber qual é, `main`, `master` e `trunk` valem no lugar dela. O tipo é um filtro no painel (**Branch type**) e um rótulo nas métricas exportadas (`ref_class`).

Os dois respondem a perguntas diferentes. Quando a **branch padrão** está vermelha, todo mundo para, porque todo trabalho parte dela. Quando um **pull request** está vermelho, muitas vezes é para isso que ele serve: ele encontrou um erro antes do merge. Contados juntos, um esconde o outro. Por isso a saúde da branch padrão e o tempo até o verde deixam os pull requests de fora, e o filtro deixa você fazer o mesmo nas outras páginas.

## Taxa de falha

A **taxa de falha** (failure rate) é a parte das execuções que falharam, ou passaram do tempo limite, entre as que passaram ou falharam. De 39 execuções assim, 26 falharam: 66,7%. As canceladas e as puladas não contam, porque nada dizem sobre o código. Home, Repositories, Failures e a página de um repositório contam assim.

## Tempo até o verde

O **tempo até o verde** (time to green) é quanto tempo a branch padrão fica vermelha: do fim da execução que falhou, ou passou do tempo limite, até o fim da próxima execução do mesmo workflow que passou. Vermelha às 10h00 e verde às 10h40 são 40 minutos. Cada workflow é contado sozinho, para que um que está quebrado não se esconda atrás de outro que passa. Enquanto nenhuma passou, o workflow está vermelho agora, e esse tempo não é contado. Execuções canceladas ou puladas não mudam nada.

O painel mostra o do meio entre os tempos que terminaram no intervalo (a mediana deles) e quantos foram. Ele precisa de pelo menos dois, porque um conserto diz pouco sobre o próximo.

## Taxa de instabilidade e minutos repetidos

Aqui, uma execução é **instável** (flaky) quando só passou depois que alguém a rodou de novo (tentativa 2 ou seguinte). Estes números ficam nas páginas que tratam disso:

| Número | O que é |
|---|---|
| **Flaky runs** (taxa de instabilidade) | A parte das execuções concluídas que é instável. As canceladas e as puladas não contam como concluídas |
| **Pull requests hit** (pull requests atingidos) | Em quantas branches de pull requests uma execução foi instável |
| **Time in reruns** (minutos repetidos) | Quanto tempo levou cada tentativa depois da primeira, tenha passado ou não: o tempo gasto outra vez no mesmo trabalho |
| **Cancelled runs** (execuções canceladas) | Quantas foram canceladas, e quanto tempo já tinham rodado |
| **Skipped runs** (execuções puladas) | Quantas foram. Elas não custam nada |

São durações de execuções. O contador exportado `mitoshi_ci_wasted_runner_seconds_total` soma o tempo de máquina dos jobs, então ele é maior quando os jobs rodam lado a lado.

Os números saem das execuções que o Mitoshi guarda, que são as mais novas de cada repositório, por isso cada bloco diz quantas contou. Com poucas execuções, leia a taxa com cuidado: nenhuma ter sido instável, nesse caso, prova pouco.

## Testes em ordem, a partir dos relatórios JUnit

O Mitoshi lista os testes mais lentos, os que mais falham e os instáveis. Ele lê esses testes do relatório que a sua ferramenta já escreve: JUnit XML, .NET TRX, JSON do Jest e do Vitest, TAP e as linhas JSON do libtest do cargo ([o comando de cada linguagem](04-sampler-action.md#native-command-per-stack)).

Guarde o relatório como um artefato com `actions/upload-artifact`, com um nome que contenha `junit`, `test-results`, `playwright`, `blob-report` ou `cypress`, por exemplo `name: junit-results`. Outros nomes funcionam quando você os põe em `tests.artifact_globs` ([CONFIG.md](../CONFIG.md#tests)). O formato é reconhecido pelo conteúdo de um arquivo `.json`, `.jsonl`, `.tap`, `.trx` ou `.xml`; os outros arquivos são ignorados. Só os artefatos com um nome desses são lidos, até 128 MiB cada um, e cada um uma vez só: o que foi lido fica guardado.

Os testes mais lentos ficam em ordem pelo tempo que 95 de cada 100 resultados deles não passaram ([os 5% mais lentos](#usual-time-and-slowest-runs)). Um teste é **instável** quando o relatório dele diz que uma segunda tentativa passou (`flakyFailure`, `flakyError`), quando ele falhou e depois passou em um mesmo relatório, ou quando falhou em uma execução e passou em outra, ou em uma tentativa seguinte, do mesmo commit e workflow. Cada lista diz quantas execuções tinham relatório; as outras são contadas, e não adivinhadas. Os relatórios enviados pelo `mitoshi run` ainda não são lidos.

## Testes instáveis e quarentena

**Tests**, Flaky lista os testes que falharam e passaram no **mesmo commit**: nada foi consertado entre uma vez e outra, então quem decidiu foi o acaso. A lista lê os mesmos relatórios da seção acima.

| Coluna | O que ela diz |
|---|---|
| **How often** (com que frequência) | A parte dos commits de um teste em que ele tanto falhou quanto passou (taxa de viradas). Um teste que falha sempre está quebrado, e não instável, e não aparece na lista |
| **Commits** | Em quantos commits isso aconteceu (viradas), de quantos em que ele rodou |
| **Last time** (última vez) | Quando foi o último commit em que ele tanto falhou quanto passou |

Um commit conta quando o teste falhou em uma execução de um workflow e passou em outra, quando uma tentativa seguinte mudou o resultado dele, ou quando o relatório diz que uma segunda tentativa passou. As máquinas de uma mesma execução nunca são comparadas entre si, nem quando dividem os testes (shards): um relatório é comparado com o de uma tentativa anterior pelo nome do artefato, com ou sem o número da tentativa nele (`junit-1`, depois `junit-2`). Execuções sem commit não contam. Abra uma linha para ver o histórico do teste: cada execução, o commit e o resultado dela.

A **quarentena** põe um teste instável de lado, com um motivo e um dia em que ela acaba. Um admin pode fazer isso com um teste de qualquer linguagem: na página de um teste que falhou ou é instável em uma execução, no histórico de um teste e nesta lista. A partir daí as falhas dele aparecem à parte, e

- não criam um achado, por isso não enviam nenhum aviso;
- não deixam vermelho um selo nem um status de commit;
- o diagnóstico as mostra em "Quarantined tests", a comparação de um pull request em uma lista só delas, e as listas de testes por último ou separadas.

Os números do passado continuam contando essas falhas. A quarentena ganha tempo, mas não conserta nada: acabe com ela quando o teste estiver consertado. Quando chega o dia marcado, o teste volta a contar, e a linha dele diz que a quarentena acabou.

[`mitoshi tests quarantine list`](10-cli-tui-mcp.md#tests) imprime a lista no formato de que uma ferramenta de testes precisa para pular esses testes. Pôr um teste de lado e acabar com isso ficam no registro de auditoria (`flaky.quarantine`, `flaky.unquarantine`) e precisam de `admin_settings` no repositório; na sua própria máquina, você pode fazer as duas coisas. A lista é guardada por repositório, no armazenamento que você configurou (memória, arquivo ou Postgres).

## Um repositório ou a frota

Toda página segue os repositórios escolhidos na barra do topo do [painel](03-the-portal.md). Com um repositório, você vê as execuções, os pull requests e os achados dele (o escopo do repositório). Com vários, ou todos, você vê as mesmas páginas para o conjunto deles (o escopo da frota), e a página Repositories põe primeiro o que está em pior estado.

A frota é o conjunto dos repositórios que um Mitoshi segue. Na sua própria máquina, são os que o seu token consegue ver, ou os que você indica: veja [quais repositórios aparecem](33-which-repositories-appear.md). Em um [servidor do time](06-team-server.md#repository-discovery), cada pessoa vê os repositórios que pode ler no GitHub, até onde a configuração e as regras de acesso do servidor permitem ([modelo de autorização](../AUTHZ.md)).

## Local e time

| | Local | Time |
|---|---|---|
| Comando | `serve`, `watch`, `tui`, `run` | `server` |
| Quem vê | Você, em `127.0.0.1` | Quem entra com a própria conta e tem acesso a um repositório |
| Token do GitHub | O seu, que fica dentro do processo | Um GitHub App, só de leitura |
| Armazenamento | Uma pasta (no início `file:$XDG_STATE_HOME/mitoshi/store`), memória ou Postgres | Memória, uma pasta ou Postgres |
| Histórico | O desta máquina, enquanto o armazenamento existir | O de todos, em um armazenamento que é seu |
| Registro de auditoria | Só existe no servidor do time | Só recebe linhas novas, ligadas por uma corrente de hashes |

O modo local não precisa de nada nos seus workflows e não envia nada a um servidor do Mitoshi. O servidor do time é você quem hospeda: é o mesmo programa, com um arquivo de configuração. Comece [na sua máquina](02-quick-start-local.md) e passe para o [servidor do time](06-team-server.md) quando quiser que as pessoas entrem com a própria conta, um histórico só para todos e os eventos que o GitHub envia. A tabela não cobre o que o seu próprio workflow envia, nem os destinos que você ligar.

## De onde vêm os dados: consultas e webhooks

O Mitoshi fica sabendo de uma execução de um de dois jeitos, e as páginas são iguais nos dois.

- **Ele pergunta ao GitHub** (polling). Um `serve` local pergunta sobre a página que você está vendo, e não pergunta nada em segundo plano, a não ser que você o inicie com `--sync=background`. O `watch` e a `tui` perguntam de tempos em tempos enquanto estão abertos: a cada 3 segundos por uma execução em andamento (`--fast`), a partir de 15 segundos por um repositório parado (`--slow`), e menos vezes enquanto nada muda. O `analyze` e o `mcp` perguntam uma vez por chamada. Nada muda nos seus workflows.
- **O GitHub conta a ele** (webhooks). O GitHub envia uma mensagem para `/api/webhook` no momento em que algo acontece: `workflow_run`, `workflow_job` e `check_run` para uma execução, `pull_request`, `pull_request_review` e `push` para a página de um pull request. Uma página aberta segue em frente na hora. Cada mensagem é conferida pela assinatura dela (HMAC). É assim que um servidor do time funciona; um `serve` local recebe as mesmas mensagens quando `MITOSHI_WEBHOOK_SECRET` está definida.

As medições do sampler chegam por um caminho próprio: por um check run, ou enviadas a um servidor com o token OIDC do job.

O que cada repositório usa neste momento, e como ligar os eventos, está em [fontes de dados](22-data-sources.md). Uma mensagem pode se perder. O detector `OPS001` avisa quando uma falhou ou nunca chegou; sem um GitHub App ele só consegue deduzir isso pelos horários, e então marca o achado como `inferred`.
