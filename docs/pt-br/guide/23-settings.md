# Configurações

<!-- description: O que cada aba de Settings muda, quem pode mudar, onde a mudança fica guardada e o que só existe no arquivo de configuração. -->

**Settings** (`g` e depois `s`) é uma página com quatro abas: General, Detection, Connections e Security. Uma aba com várias páginas tem um seletor no fim das abas. Cada página tem um endereço próprio, como `/settings/data`, então dá para mandar o link de uma, e cada configuração também (`/settings/data?at=<name>`): **Find a setting**, em todas as páginas, leva você até ela. As mudanças em repositórios seguidos, consultas, detectores e limites são escritas no `mitoshi.yaml` em uso e valem no servidor que está rodando.

## Abas

| Página | O que você faz ali |
|---|---|
| **General**, Repositories | Acrescentar um repositório (seguir) pelo nome ou pelo endereço, depois de conferir se o token pode lê-lo, tirar um (deixar de seguir) e marcar os favoritos. Na sua máquina, a lista mostra também os que o Mitoshi segue porque o seu token pode lê-los |
| **General**, Display | Claro ou escuro (modo escuro), a distância entre as linhas, as requisições ao GitHub no menu, o fuso horário, como os números e as durações são escritos, e o intervalo de tempo e a atualização com que uma página abre. Fica só neste navegador e vale na hora |
| **General**, Server | De quanto em quanto tempo o GitHub é consultado, com quantas execuções anteriores os detectores comparam, o armazenamento (tipo e caminho), por quanto tempo ficam guardados as execuções, as medições, os logs e o registro de auditoria, os caches do servidor e deste navegador, com um botão para limpar cada um, o estado do arquivo de configuração (quando foi lido, a linha de um erro, as chaves que esperam por um reinício) e como as pessoas entram: na sua própria máquina, ninguém precisa |
| **Detection**, Detectors | Ligar ou desligar um detector e ajustar os números dele. Cada número tem um nome, a unidade, a faixa de costume e o valor do início, e a linha do detector diz quantas das últimas 30 execuções concluídas ele marca, ou marcaria com o que você digitou. Um campo vazio volta ao valor do início |
| **Detection**, CI prices | Só para administradores: o multiplicador e os dólares por minuto de cada classe de runner, e a taxa dos runners próprios, que dão preço à página de [custo de CI](25-ci-cost.md). Cada vez que alguém salva, fica uma versão e uma linha na auditoria |
| **Connections**, Tokens | De onde vem o token do GitHub, as permissões (scopes) e o limite dele, o token do sampler e os tokens para scripts. Os valores nunca são mostrados |
| **Connections**, Organizations | Só para administradores, quando o servidor encontra os repositórios sozinho: marque os donos que quer mostrar (com o número de repositórios de cada um) ou escolha **Every one** (todos). Salvo, auditado e aplicado na hora à barra lateral, às páginas da frota e às consultas; só leitura, com o motivo, quando `--org` ou `discover.orgs` já decide isso. Veja [quais repositórios aparecem](33-which-repositories-appear.md#choose-the-repositories) |
| **Connections**, Integrations | Os clientes de IA, o GitHub App e os eventos dele, os destinos de avisos e como cada repositório é lido: [fontes de dados](22-data-sources.md) |
| **Connections**, Extensions | Em um servidor local, e para administradores de um servidor do time: as [extensões](31-extensions.md) instaladas, cada uma com um botão de ligar, o que ela acrescenta e já fez, o que está errado e onde; **Read it now** (ler agora) e modelos para copiar |
| **Security**, Access | Só para administradores de um servidor do time: quem está conectado, com o papel de cada pessoa, a linha de onde ele veio e **Sign out** (desconectar); as linhas que dizem quem pode ler o quê, mudadas no lugar e salvas no pé da página; **Check a person** (conferir uma pessoa), antes mesmo de ela entrar; as contas de serviço e os tokens de todos; as formas de entrar; e apagar uma pessoa, um repositório ou uma organização. Veja [login e acesso](07-auth-and-access.md) |
| **Security**, Policy | Administradores e auditores: as regras na ordem do arquivo de política, cada uma com quem, onde e o quê, o que cada papel pode fazer, e **Ask the policy** (perguntar à política) para uma pessoa e um repositório. As regras são mudadas no arquivo |
| **Security**, Audit log | Administradores e auditores: o que foi feito neste servidor, dia por dia, uma frase para cada coisa, como "Ana opened the runs of vtc, 14 times" (a Ana abriu as execuções de vtc 14 vezes). Uma linha se abre na pessoa, na ação, no alvo, na requisição e no hash, cada um com um botão que copia. O filtro aceita quem, o quê, em qual repositório ou configuração, a resposta e os dias. O pé da página diz se o registro foi alterado e baixa o que o filtro mostra. Veja [governança](../GOVERNANCE.md#audit-log) |
| **Security**, Compliance | Administradores e auditores: a versão e o commit deste programa, a lista das partes dele com as licenças, todas as bibliotecas e os documentos que uma análise de segurança pede |
| **Assistant** | Só para administradores, e só quando quem opera o servidor configurou o assistente: o limite definido por quem opera e o que a organização liga e desliga. Veja [o assistente de IA](18-ai-assistant.md) |

## Para onde vão as mudanças

| Modo | Comportamento |
|---|---|
| `serve` com um arquivo de configuração | As edições reescrevem as chaves que as páginas gerenciam (`repos`, `polling`, `thresholds`, `disable`, `rules`, `sinks`). Os comentários e a ordem são mantidos, e o arquivo é trocado de uma vez só |
| `serve` sem arquivo | A primeira vez que você salva cria `$XDG_CONFIG_HOME/mitoshi/mitoshi.yaml` com modo 0600 |
| Só leitura | A página diz por quê, por exemplo que é o arquivo ou o servidor que gerencia aquela parte |
| Servidor do time com `platform.settings: database` | Os vínculos e as seções `detectors`, `polling` e `dashboard` ficam em versões no Postgres, e duas pessoas editando não apagam a mudança uma da outra. Veja [governança](../GOVERNANCE.md#versioned-settings) |

O arquivo pode ser mudado à mão ao mesmo tempo: o servidor o acompanha sem reiniciar, e salvar na página lê o arquivo antes, então nenhum dos dois apaga o outro. Enquanto o arquivo tem um erro, a página diz qual linha está errada e não salva nada.

Um valor inválido é recusado, com o nome do campo. Um repositório novo é recusado quando o GitHub não deixa o token lê-lo.

## O que fica no arquivo

As suas regras e destinos são editados na página [Alerting](21-alerting.md). Os detectores externos, os blocos do quadro, `features`, o [projeto do Jira](../CONFIG.md#issues) das issues novas e os repositórios com um [selo](../CONFIG.md#badges) são editados no `mitoshi.yaml`: veja [configuração](08-configuration.md). As chaves que a página não gerencia ficam intactas quando ela salva.

A API por trás da página é `GET` e `PATCH /api/settings`, descrita em [CONFIG.md](../CONFIG.md#repos-and-polling).
