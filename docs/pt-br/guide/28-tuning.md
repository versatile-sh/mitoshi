# O que mudar

<!-- description: O que mudar primeiro, para onde vai o tempo de uma pipeline, o que uma mudança faria, tamanhos de runner, caches, desperdício e o YAML de cada sugestão. -->

**What to change** (`/tuning`) é a primeira visão de **Performance**. Ela responde a duas perguntas sobre uma pipeline: o que mudar primeiro e para onde vai o tempo. Ela cobre todos os repositórios seguidos até você escolher um e segue o intervalo de tempo da barra do topo. Ela lê e calcula; nunca edita um workflow. Toda sugestão termina em um YAML para você colar. As visões ao lado entram em uma parte da resposta:

| Visão | Use para |
|---|---|
| **What to change** | Ver as mudanças que valem a pena, com o que cada uma economiza, e para onde vai o tempo dos runners |
| **What if**, aberta a partir de uma mudança ou com **Try a change of your own** | Mudar um workflow no papel e comparar a duração, o caminho mais longo e o custo novos com os de hoje |
| **Runners** | Comparar a CPU e a memória que um job usou com o runner que ele tem |
| **Caches** | Ver o que cada repositório guarda no GitHub, o que ninguém lê e se um cache compensa |
| **Waste** | Listar o tempo de máquina que não serviu para nada |

O repositório, o workflow, a visão e as mudanças que você experimenta fazem parte do endereço, então um link copiado mostra a mesma página. O repositório e o workflow são os filtros de todas as páginas, então continuam escolhidos quando você vai para outra.

## Para onde vai o tempo

O mapa desenha o tempo de máquina do intervalo: uma caixa por workflow, dividida por tipo de etapa. Escolha um workflow para ver os jobs dele e as etapas de cada um. A cor é o tipo de etapa, a mesma em toda parte: testes, builds, instalações, lint e checagens, checkout, preparação de ferramentas, cache, envios e outras etapas. O tipo é lido das palavras do nome da etapa; uma etapa grande cujo nome não diz nenhum fica com o próprio nome, em cinza. **Table** mostra os mesmos números em linhas.

O tempo de máquina é o tempo de todos os runners somado. Um job de dez minutos em quatro máquinas são quarenta minutos aqui e dez minutos de espera. Para encurtar a espera, olhe o caminho mais longo em **What if**; para gastar menos, olhe este mapa.

O GitHub lista todas as execuções do intervalo, mas os jobs de cada uma custam uma requisição, então eles são lidos por amostra: as 20 execuções mais novas de cada workflow, 150 ao todo. Cada workflow é depois ampliado para o número de execuções dele. A linha abaixo do mapa diz quantas foram lidas.

## As mudanças

Cada linha é uma mudança em um workflow, com o que ela economiza em uma execução e em 30 dias, no ritmo do intervalo. As que mais tiram espera em 30 dias vêm primeiro, depois as que mais economizam dinheiro. Abra uma linha para ver o YAML, o que conferir antes de mudar, como o número foi calculado e **Try it in What if** (experimentar em What if).

| Mudança | Aparece quando | Confiança |
|---|---|---|
| Rodar os testes em outro número de máquinas | O job está no caminho mais longo e a etapa mais longa dele roda testes | Média com 5 execuções e uma execução calculada a até 5% da de costume, senão baixa |
| Iniciar um job sem esperar por outro | Os dois estão no caminho mais longo e nenhuma etapa deles entrega arquivos | Baixa: só o arquivo do workflow pode dizer se o job precisa do outro |
| Fazer o cache funcionar toda vez | As instalações de um job são muito mais rápidas no quarto mais rápido das execuções dele | Baixa |
| Passar a etapa mais longa para um job próprio | Uma etapa é mais da metade do trabalho de um job no caminho mais longo | Baixa |
| Juntar dois jobs curtos em um | Dois jobs de menos de um minuto são cobrados como um minuto cada | Média com 5 execuções e uma execução calculada a até 5% da de costume, senão baixa |
| Usar um runner menor | As medições mostram que um menor basta | Alta com 3 execuções medidas, senão média |
| Usar um runner maior | A CPU ficou cheia por metade do tempo | Baixa: o tempo mostrado é o melhor caso |
| Cancelar execuções que um commit mais novo ultrapassou | Isso aconteceu no intervalo | Alta quando 3 execuções ou mais foram ultrapassadas, senão baixa |
| Pular o workflow em mudanças de documentação | Pull requests que só mudaram documentação o rodaram inteiro | Média com 3 execuções assim ou mais, senão baixa |
| Fazer uma etapa repetida uma vez só | A mesma etapa de build ou de instalação rodou em muitos jobs de uma execução ([PAR005](09-detectors-and-diagnosis.md)) | Média quando foi vista em 3 execuções ou mais, senão baixa |

Uma mudança em um job aparece quando economiza pelo menos 10 segundos e 5% da execução, ou 5% do custo dela; as três últimas linhas aparecem quando ocupam pelo menos 1% do tempo de máquina do workflow. Cada mudança é medida sozinha contra o que existe hoje: duas juntas podem economizar menos que a soma, por isso a página não mostra um total. Experimente as duas juntas em **What if**.

## What if: e se?

Abra a partir de uma mudança, ou com **Try a change of your own** (experimente uma mudança sua), que lista primeiro os workflows com mais espera. A partir dos jobs do workflow, do que cada um espera e do tempo de costume de cada etapa, o Mitoshi calcula uma execução e a desenha como uma linha do tempo, com o caminho mais longo em uma cor própria. Então ligue uma ideia, ou escolha um job e mude:

- o número de máquinas de um job que roda testes;
- o runner que ele usa;
- um cache que sempre funciona;
- uma dependência pela qual ele deixa de esperar;
- uma etapa tirada, ou passada para um job próprio.

Os quatro números mostram na hora a duração, o custo, o tempo de máquina e as máquinas novos ao lado dos de hoje. **What this assumes** lista o que a previsão dá como certo, por exemplo que os testes continuam divididos entre as máquinas de um jeito tão desigual quanto hoje.

**Quão exata é a conta.** O jeito de calcular uma execução é conferido contra o histórico antes que a página diga qualquer coisa. Cada execução medida é calculada a partir dos jobs dela, e o resultado é comparado com a duração que ela teve; a execução planejada é comparada com a de costume. A página mostra a maior das duas diferenças. Acima de 10%, não dá para experimentar mudanças nesse workflow, e a página diz isso.

Dá para experimentar mudanças em um workflow quando pelo menos 3 execuções do intervalo passaram na primeira tentativa com os mesmos jobs; são usadas as 40 mais novas. As dependências vêm do arquivo do workflow. Quando não dá para ler o arquivo, elas são deduzidas dos horários das execuções, e a página as marca.

**What if** lê mais execuções do workflow dele do que a lista de mudanças pode ler de todos. Por isso a mesma mudança pode diferir em alguns segundos entre as duas.

## Runners

Um tamanho precisa de medições: adicione o [sampler](04-sampler-action.md) a um job e rode uma vez. Sem medições, a página diz isso e não julga nada.

| Coluna | Significado |
|---|---|
| **Runner** | O runner do job e, depois de uma seta, o que serve melhor para ele |
| **CPU** | Quanto o processador trabalhou, fora os 5% do tempo em que ele mais trabalhou |
| **Memory** | O máximo em uso em qualquer momento |
| **Fit** | Se o runner tem o tamanho certo, memória de menos, a CPU cheia ou mais do que o job precisa |
| **Time** e **After** | Quanto uma máquina costuma levar hoje, e quanto levaria no runner que vem depois da seta |
| **30 days** | O que a troca faz com a conta, no ritmo do intervalo. **After** e **30 days** ficam vazios quando o runner do job está certo |

Um runner serve quando tem um quarto a mais de memória do que o job já usou e o deixa no máximo um décimo mais lento. As regras:

- **Primeiro a memória.** Um job que usou 90% da memória recebe a sugestão de subir, custe o que custar.
- **Menor** só quando é pelo menos 10% mais barato. Os momentos que usaram mais núcleos do que o runner menor tem demoram mais, na mesma proporção.
- **Maior** só quando a CPU ficou cheia por metade do tempo. O tempo mostrado é o melhor caso, porque o trabalho pode não usar todos os núcleos.

São necessárias pelo menos 10 medições. Valem as 3 execuções mais novas que passaram, para os 12 workflows que mais rodam. Os tamanhos e os rótulos são os da documentação do GitHub na data que a página mostra. Um runner próprio não tem lista de tamanhos, então só aparece o que o job precisa.

## Caches

A primeira tabela mostra quanto cada repositório guarda em caches. O GitHub dá 10 GB a um repositório, a não ser que o dono tenha aumentado, apaga os caches usados há mais tempo quando o espaço enche e apaga qualquer cache sem uso por 7 dias.

Escolha um repositório para ver o resto:

| Bloco | Mostra |
|---|---|
| **What is kept**, Caches | Os caches agrupados pela parte da chave que não muda, e os que nunca foram restaurados: com mais de um dia e sem uso depois de salvos |
| **What is kept**, Artifacts | Quanto cada artefato ocupa, por quanto tempo é guardado e em que tamanho ele se estabiliza se o ritmo continuar |
| **What to change** | Guardar por menos tempo, ou salvar caches só na branch padrão |
| **Does the cache pay** | O tempo para restaurar e salvar contra o tempo que as instalações levam a menos quando o cache funciona. Um job só é julgado quando as execuções dele mostram os dois casos |

**Uma execução aproveitou o cache?** O log de cada job diz: `GET /api/run/cache` dá, para cada etapa, um acerto com a chave pedida, um acerto parcial por uma chave de restauração, uma falta ou um salvamento, com o tamanho e o tempo. Um `mitoshi serve` local lê os logs de uma execução concluída uma vez, em uma requisição, e guarda o que eles disseram: uma execução antiga continua mostrando isso depois que o GitHub apaga os logs dela.

Um cache que um pull request salva só pode ser lido por aquele pull request. Muitos deles expulsam os caches que todos usam.

Esses números são lidos do GitHub quando você abre a visão e guardados por 10 minutos. O token precisa poder ler o Actions do repositório (`actions: read`); quando não pode, a página diz quais repositórios não conseguiu ler.

## Desperdício

| Motivo | O que é contado |
|---|---|
| **Overtaken by a newer commit** (ultrapassada) | O tempo que uma execução continuou depois que um commit mais novo da mesma branch iniciou a dele. A branch padrão fica de fora |
| **Run again** (rodou de novo) | Os jobs que uma tentativa posterior da execução refez |
| **Documentation only** (só documentação) | Execuções inteiras de pull requests que não mudaram nada além de documentação |
| **Repeated in many jobs** (repetida em muitos jobs) | A mesma etapa em vários jobs de uma execução: todas as cópias menos uma |
| **Getting ready** (preparação) | Checkout, preparação de ferramentas, caches e instalações, quando ocupam pelo menos um quarto do tempo de máquina |

Os tipos se sobrepõem: uma instalação repetida também é tempo de preparação. A página não dá um total.

## Quando um workflow ficou mais lento

A visão da frota em [Trends](03-the-portal.md#trends) marca o momento em que um workflow mudou de velocidade, com a primeira execução depois dele. O método é fixo e dá a mesma resposta para as mesmas execuções:

1. Ele só compara o que pode ser comparado: execuções que passaram na primeira tentativa, de um workflow, um evento e um tipo de branch, as 120 mais novas.
2. Ele experimenta cada ponto entre duas execuções com pelo menos 5 de cada lado e fica com o que melhor as separa pela ordem. Uma única execução lenta não consegue mudar um teste de ordem.
3. Quanto mais ele procura, mais prova pede: o teste é corrigido por cada ponto, por cada workflow e pelas execuções que se parecem com as anteriores.
4. Ele pede um degrau que faça diferença: pelo menos 15% e 20 segundos, os limites de [REG001](09-detectors-and-diagnosis.md), com 85% dos pares de uma execução antes e uma depois na mesma ordem. Um degrau que veio e foi embora em um dia fica de fora.

Em 4000 históricos simulados de cada tipo, sem nenhuma mudança, ele apontou no máximo 3 quando as execuções eram independentes, 35 quando cada uma se parecia com a anterior e 94 quando se parecia muito. Um degrau de 30% em um de 20 workflows foi encontrado depois de seis execuções em 186 de 200 frotas, e depois de oito ou mais em pelo menos 198. Uma piora lenta não tem um momento para marcar; para isso, leia a linha da duração de costume.

## O que é lido do GitHub

| O quê | Quanto | Fica guardado por |
|---|---|---|
| A lista de execuções | Todas as do intervalo, até 1000 por pergunta, de até 100 repositórios | 5 minutos |
| Os jobs de uma execução | 20 execuções por workflow, 150 ao todo; até 40 de um workflow para What if | Como qualquer execução |
| Os arquivos de workflow | Um para cada um dos 24 workflows com mais execuções | 30 minutos |
| As medições | 3 execuções de cada um dos 12 workflows mais ativos | 30 minutos |
| Pull requests e deploys | Os do intervalo | 10 minutos |
| Caches e artefatos | Quando alguém pede | 10 minutos |
| Os logs dos jobs, para os caches de uma execução | Quando alguém pede: um para cada job concluído com uma etapa que pode ter cache | Um dia, e depois disso vêm do armazenamento do servidor |

Toda leitura passa pelo orçamento de requisições do servidor. Uma página responde com o que tem depois de dois segundos, diz quanto ainda está sendo lido e se completa sozinha.

## CSV, API e agentes

**CSV** baixa as mudanças, os tamanhos de runner, os caches, os artefatos ou o desperdício; ele precisa da ação `export`. Os endereços estão em [CONTRACT.md](../../CONTRACT.md#http-api): `GET /api/tuning`, `/api/tuning/whatif`, `/api/tuning/runners` e `/api/tuning/storage`. Os agentes leem as mesmas respostas com `get_tuning`: veja [agentes](15-agents.md).

O Mitoshi não aplica nada. Os nomes de jobs, etapas e chaves são texto dos seus repositórios e aparecem como tal.
