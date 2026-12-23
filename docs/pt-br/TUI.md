# O painel no terminal

<!-- description: As execuções, os jobs, as etapas e os achados ao vivo no terminal, com as teclas, as cores, a cópia por SSH e um servidor do time como fonte. -->

`mitoshi tui [<run> | owner/name] [--repo owner/name ...] [--api-url url]` mostra os mesmos dados ao vivo que o `serve`, dentro do terminal. A leitura do GitHub, os cálculos e as consultas rodam no próprio processo: não há servidor HTTP nem porta, e o token nunca sai do programa.

`--server URL` troca a fonte: a TUI lê um servidor do time com a sessão salva por `mitoshi login --server URL` (consultas REST a cada 2 a 4 segundos; `internal/tui/remote.go`) e mostra uma sessão recusada na linha de erro.

- Sem nenhuma palavra e sem `--repo`, ele lista as execuções do repositório do clone em que foi iniciado.
- `--repo` pode se repetir. Uma execução, dada pelo endereço ou pelo número, por um pull request (`owner/name#12`) ou pelo endereço de uma branch ou de um commit, acrescenta o repositório dela e abre essa execução ([o que vale como uma execução](guide/10-cli-tui-mcp.md#say-which-run)); `owner/name` acrescenta um repositório.
- Um repositório que não dá para ler diz o motivo na lista, com as mesmas palavras do `analyze`.
- Sem um terminal na saída, o comando termina com um erro.

## Telas

**Lista de execuções.** Uma linha por execução, as mais novas primeiro: o sinal do estado, o workflow, o título, a branch, a idade, a duração com uma seta de tendência contra o tempo de costume das execuções anteriores (seta vermelha para cima, pior; verde para baixo, melhor; `≈`, igual), os jobs prontos como uma barra com `done/total`, e o número de achados com a maior gravidade. As colunas somem a partir da direita quando o terminal fica estreito; o título sempre fica.

**Execução.** Um cabeçalho (título, workflow, branch, sha curto, evento, quem iniciou, tempo decorrido, previsão de término, porcentagem total, jobs prontos, tendência) e depois:

- jobs: uma barra horizontal por job, na escala da largura do terminal, com o tempo de espera apagado, as etapas coloridas por tipo, a etapa em andamento animada, um `┃` marcando o agora, `◆` no caminho mais longo e um eixo de tempo abaixo.
- por que falhou, só quando um job falhou: uma linha por causa com o tipo, o título e o arquivo e a linha, depois as linhas do log em volta da causa escolhida e o que fazer em seguida. Uma execução que falhou abre neste quadro, com o job vermelho escolhido. Os logs são lidos uma vez por job.
- etapas do job escolhido: duração, porcentagem do job, nível e porcentagem do andamento, a base da estimativa (a partir de 140 colunas), diferença em relação ao histórico, marca de saturação. Quando não cabem todas, aparecem as que estão em volta da etapa que falhou ou da que está em andamento.
- uso: CPU média e pico de memória por etapa do job escolhido, em barras, com `│` entre as etapas. Sem medições do runner, a tela diz isso.
- conjuntos de shards (as partes de uma suíte dividida entre máquinas): razão, duração máxima e média, equilibrado ou não.
- achados: gravidade, título, a linha `vs` com a comparação, a economia estimada; o achado escolhido mostra a correção sugerida.

## Teclas

| Tecla | Lista de execuções | Execução |
| --- | --- | --- |
| `j` `k`, setas | mover | mover no quadro com foco |
| `g` `G` | primeira, última | |
| `enter` | abrir a execução | em um job vermelho: por que falhou |
| `p` | os pull requests abertos, com os checks deles | |
| `a` `r` `f` `s` | todas, em andamento, com falha, com sucesso | |
| `/` | buscar workflow, título, branch, pessoa (`enter` mantém, `esc` limpa) | |
| `tab`, `shift+tab` | | passar de um quadro a outro: jobs, achados, por que falhou |
| `c` | | copiar o JSON da análise para a área de transferência |
| `q` | sair | voltar à lista |
| `esc` | limpar a busca | voltar à lista |
| `?` | ajuda | ajuda |
| `ctrl+c` | sair | sair |

## Comportamento no terminal

- `NO_COLOR` (qualquer valor não vazio) e `TERM=dumb` desligam as cores; as telas continuam legíveis pelos sinais e pela marca de seleção `>`.
- As cores vêm de `internal/tui/palette.go`: tinta `#0e1116` e papel `#f5f5f2` para o texto, e uma cor para cada tipo de etapa, cada gravidade e cada tipo de falha.
- 80 colunas é o mínimo do desenho; terminais mais estreitos perdem colunas e cortam linhas, mas nunca as quebram.
- A cópia usa a sequência OSC 52, então chega à área de transferência local por SSH. Dentro do tmux a sequência é embrulhada para passar (`set -g allow-passthrough on`). Um conteúdo acima de 100 kB é recusado.
- Teclas que chegam juntas, como em uma conexão lenta ou vindas de um script, contam uma a uma. Um texto colado só vai para a busca.
- O texto que veio do CI (títulos, branches, nomes de etapas, linhas de log) tem os caracteres de controle e as marcas de direção trocados antes de ser desenhado, então um título hostil não consegue mover o cursor nem escrever na área de transferência.

## Atualização ao vivo

A tela acompanha as consultas ao GitHub: as mudanças na lista e nas execuções são desenhadas quando chegam, e um passo por segundo move o tempo decorrido, a previsão e a animação da etapa em andamento entre uma consulta e outra.

## Testes

O desenho é uma função pura: `renderRuns(state, width, height)` e `renderRun(state, width, height)` devolvem textos. Os arquivos de referência em `internal/tui/testdata` guardam os desenhos com 80 e 140 colunas do exemplo `vtc-675-attempt1`; uma referência que falta é escrita na primeira vez e precisa entrar no commit.
