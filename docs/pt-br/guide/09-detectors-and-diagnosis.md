# Detectores e diagnóstico

<!-- description: Tudo o que o Mitoshi procura em uma execução, com o que cada achado compara e sugere, e como ele tira do log o motivo de uma falha. -->

Um detector é uma checagem com regra fixa sobre uma execução, as medições dela, quando existem, e o histórico do mesmo workflow. Cada achado diz em palavras simples o que está errado (`title`), o que aconteceu, com os números (`happened`), e o que fazer primeiro (`action`, um texto e um tipo). Com eles vêm um `id`, uma `severity` (a gravidade: `critical`, `high`, `medium`, `low`, `info`), uma `confidence` (a confiança), a `evidence` (os números que o sustentam), uma linha `vs` que diz com o que ele foi comparado e uma estimativa em `savings`. O Mitoshi nunca executa a ação.

O detector escreve essas frases uma vez só, e todo lugar as mostra como são: as páginas, o Slack e o Teams, o comentário no pull request, o `mitoshi analyze`, o terminal e um assistente de IA. As frases são em inglês, como o resto do aplicativo. Os nomes dos seus jobs, etapas e arquivos ficam ao lado da frase, nunca dentro dela. Uma análise guardada antes de existirem essas frases não tem `happened` e mostra só o título.

Veja o que uma execução produziu:

```sh
mitoshi analyze <run-url> --format json
```

## Catálogo

| ID | Nome no aplicativo | Encontra | Agora contra o ideal | O que fazer |
|---|---|---|---|---|
| PAR001 | Uneven split | Uma parte de um job dividido que demora muito mais que as outras (shards desequilibrados) | O job mais lento do grupo contra a média de todos (a partir de 25% a mais e 30 s) e contra a divisão igual | Dividir o trabalho pelo tempo que ele leva |
| PAR002 | Jobs that decide the end | Os jobs que rodaram um depois do outro até o fim da execução (o caminho mais longo) | O tempo deles contra a duração da execução | Acelerar primeiro o mais longo; um job fora dessa corrente não faz a execução acabar antes |
| PAR004 | One long step | Uma etapa que ocupa a maior parte do job dela (etapa dominante) | A parte da etapa no job (mais de 50% e pelo menos 2 min) | Dividir a etapa ou deixá-la mais rápida; fora do caminho mais longo, isso só economiza tempo de máquina |
| PAR005 | Repeated work | A mesma etapa de build ou de instalação em vários jobs de uma execução | O tempo de máquina de todas as cópias contra rodar uma vez só (3 jobs ou mais, 2 min ou mais) | Rodar uma vez e passar o resultado adiante por artefato ou cache |
| PAR006 | Waiting for a machine | Jobs que esperaram até uma máquina pegá-los | A espera de um job (1 min ou mais) | Acrescentar máquinas ou iniciar menos jobs ao mesmo tempo |
| QUE001 | Long waits | Esperas longas por um tipo de máquina em uma execução | Os 5% mais lentos dos jobs desse tipo esperaram 2 min ou mais (p95), em 3 ou mais jobs iniciados | Acrescentar máquinas desse tipo ou iniciar menos desses jobs ao mesmo tempo |
| SET001 | Getting ready | Um job que gasta boa parte do tempo preparando as ferramentas | A parte da preparação no job (mais de 25%) | Guardar as ferramentas em cache ou em uma imagem pronta |
| CAC001 | Cache cost | Um cache que demora para ser buscado ou salvo | O tempo das etapas de cache (30 s em uma, 1 min em todas de mesmo nome) | Ver se o cache é encontrado e o tamanho dele |
| RES001 | Idle machine | Uma máquina grande que teve pouco a fazer | O processador ocupado menos de 25% do tempo, com 4 núcleos ou mais | Usar uma máquina menor, ou deixar o job fazer mais coisas ao mesmo tempo |
| RES002 | Processor at its limit | Etapas que deixaram o processador cheio (CPU saturada; precisa de medições) | O processador pelo menos 90% ocupado, ou trabalho esperando por ele, em 2 medições seguidas. Um só achado da execução traz os jobs, o pior primeiro | Usar uma máquina com mais núcleos, ou dividir a etapa em vários jobs |
| RES003 | Memory nearly full | Uma etapa que quase acabou com a memória, ou um processo que o sistema encerrou (OOM; precisa de medições) | A memória pelo menos 90% cheia, ou trabalho esperando por ela, em 2 medições seguidas; ou um processo encerrado | Fazer a etapa usar menos memória, ou usar uma máquina com mais |
| RES004 | Waiting for the disk | Uma etapa que ficou esperando o disco (precisa de medições) | Uma espera pelo disco de 20% ou mais, em 2 medições seguidas | Gravar menos, ou usar uma máquina com um disco mais rápido |
| REL003 | Close to the time limit | Um job que usou quase todo o tempo limite, ou chegou a ele | A duração contra o limite (85%) | Encurtar o job; aumentar o limite só se o trabalho deve mesmo levar esse tempo |
| REG001 | Slower than usual | Um job ou uma etapa que demorou mais que de costume (regressão) | Esta execução contra o tempo de costume: o do meio entre as execuções anteriores que dá para comparar (15% e 20 s). O tempo perdido define a gravidade (5 min alta, 2 min média) | Ver o que mudou desde a última execução de duração normal |
| CST001 | Cost | Quanto a execução custou pelo preço de tabela | O custo até agora contra `budget_usd` (desligado em 0) | Começar pelos jobs mais longos e pelas máquinas mais caras por minuto |
| FAIL001 | Test failure | Um teste que falhou | Pelo log do job | Rodar só esse teste, depois corrigir o código ou o teste |
| FAIL002 | Lint failure | O que uma checagem do código encontrou | Pelo log do job | Rodar a mesma checagem na sua máquina |
| FAIL003 | Build failure | Código que não compilou | Pelo log do job | Corrigir o primeiro erro; os seguintes costumam vir dele |
| FAIL004 | Machine failure | Uma máquina que parou ou perdeu a conexão, um disco cheio, um processo encerrado por falta de memória | Pelo log do job ou pelas anotações | Rodar o job de novo; se repetir, olhar a memória e o disco |
| FAIL005 | Download or network failure | Algo que não pôde ser baixado, ou versões que não combinam | Pelo log do job | Rodar de novo depois de um erro de rede; nos outros casos, corrigir a versão ou o lockfile |
| FAIL006 | Permission or secret failure | Algo que o job não tinha permissão para fazer | Pelo log do job | Dar ao job a permissão ou o segredo que falta |
| FAIL007 | Flaky failure | Uma falha que passou quando o mesmo commit rodou de novo | A execução seguinte do mesmo commit | Repetir o teste até ele falhar, corrigir o tempo ou a ordem de que ele depende, acompanhar na quarentena |
| OPS001 | Event delivery | Um evento do GitHub que não chegou, ou que não iniciou nenhuma execução | A entrega entre o GitHub e o Mitoshi | Enviar de novo, conferir o gatilho do workflow e o webhook |
| OPS002 | Machines available | Um job que nenhuma máquina pegou por muito tempo, ou uma máquina sua fora do ar | Uma espera de mais de 10 min, ou nenhuma máquina que sirva | Pôr a máquina no ar de novo ou corrigir `runs-on` |
| VTC001 | Hint of vtc | O que o vtc achou enquanto rodava os testes | Uma dica no [registro da execução do vtc](26-vtc.md), no artefato do job (uma por tipo e assunto, no máximo 10 por execução), com o que o vtc contou como economia | Seguir a dica: ela diz o pacote ou o teste e o que mudar |

As gravidades e os limites da tabela são os do início. Ajuste-os na [configuração](08-configuration.md), acrescente os seus com regras ou detectores externos e desligue qualquer um pelo id. A palavra entre parênteses é a que um especialista procuraria; os ids, as chaves da configuração e os nomes em `evidence` não mudam com as palavras. Os detectores `FAIL` e `OPS` precisam do diagnóstico descrito abaixo; sem ele, ficam em silêncio. Os que precisam de medições aparecem em `coverage.skipped` na análise quando o [sampler](04-sampler-action.md) não rodou.

O texto do CI (nomes de testes, arquivos, mensagens) nunca é copiado para uma frase; ele fica no mapa `untrusted` do achado.

## Como ler um insight

A aba Insights junta o mesmo achado de vários workflows e põe os resultados em ordem do tempo que custam por semana, com os críticos primeiro. O número por semana só aparece depois de pelo menos um dia observado, e é um ritmo nos dias das execuções que foram lidas, e não uma previsão. Cada item diz o que aconteceu, quanto custa e o que fazer, mostra os números por trás e oferece uma correção quando há uma: um trecho para copiar e adaptar, montado com os números do achado e nunca executado por você. O selo de confiança diz a regra e os limites em vigor que geraram o achado. As economias de insights diferentes podem se sobrepor, então nunca são somadas em um total.

A página **Insights** do menu faz o mesmo para todos os repositórios seguidos. Os números do topo e os dois gráficos contam só o maior achado de cada workflow, porque os achados de um workflow podem apontar para os mesmos minutos. Um insight é **novo** quando foi visto nos últimos sete dias do intervalo e em nenhuma execução dos sete dias antes que tenha sido lida; um workflow sem uma execução assim não é comparado, então não gera novos. Os filtros ficam no endereço: `/insights?severity=high&detector=CAC001&new=1`.

Uma execução que ninguém abriu aparece na lista, mas não é lida, porque os jobs dela custam requisições ao GitHub. A página diz quantas faltam, e **Read 10 more** lê as próximas dez, das mais novas para as mais velhas.

## Diagnóstico

O diagnóstico transforma um job que falhou em uma lista de falhas. O Mitoshi baixa o log de um job concluído (só o fim, quando ele passa de 5 MB), divide o log em etapas e passa um leitor por ferramenta: `go test`, `go build`, jest e vitest, Playwright, Cypress, pytest, JUnit, golangci-lint, eslint, oxlint, tsc, npm, pnpm, yarn, docker, e regras gerais de runner, GitHub, git e registros de pacotes. Se nenhum reconhece o log, o código de saída da última linha `##[error]` classifica a etapa.

Tipos de falha: `test`, `lint`, `build`, `timeout`, `cancelled`, `infra`, `dependency`, `permission`, `gate`, `unknown`. A falha de um teste que um admin pôs em quarentena traz `quarantined`, aparece à parte e não gera achado. Cada falha traz um id estável, a ferramenta, um título, o arquivo e a linha quando dá para saber, um trecho de no máximo 30 linhas, a linha dela no log do job, uma dica com o comando para reproduzir e `flaky`.

Ajustes que olham a execução inteira: falhas idênticas em jobs irmãos viram uma só, com uma contagem; a falha genérica de um job que só confere os outros (como `ci-ok`) vira uma falha `gate`, que aponta para os jobs de que ele depende; um job cancelado é explicado quando uma execução mais nova do mesmo workflow e da mesma branch começou em até 90 s (cancelada pela mais nova) ou quando um irmão da matriz falhou logo antes (fail-fast).

Os problemas de entrega são dos tipos `webhook_failed`, `webhook_missing`, `runner_offline`, `queued_too_long` e `rate_limited`. Com um GitHub App configurado, as entregas de webhook que falharam são lidas do GitHub. Sem ele, os problemas são deduzidos pelos horários e marcados como `inferred`.

Leia pela API:

```sh
curl -s "http://127.0.0.1:7788/api/run/diagnosis?repo=owner/name&id=123&attempt=1"
```

A página **Failures** do menu junta o mesmo diagnóstico de todos os repositórios seguidos. Uma causa conta uma vez por execução; as causas que não são do código de ninguém (`infra`, `dependency`, `permission`, `timeout`) são uma linha só para todos os repositórios, e as outras ficam com o repositório delas. Uma execução fica com a causa que quebrou a maior parte dos jobs dela, nunca com o job que só repete outra falha, e em **flaky** quando cada uma das causas também passou no mesmo commit. A página usa só as execuções que o Mitoshi já leu e diz quantas das que falharam isso representa; **Read** lê as próximas dez. Os filtros ficam no endereço: `/failures?view=runs&kind=test&red=1`.

O painel mostra o diagnóstico de uma execução na aba **Failures** dela. A tabela de leitores, os limites e os códigos de erro estão em [DIAGNOSIS.md](../DIAGNOSIS.md).
