# Quais repositórios aparecem

<!-- description: Escolha os repositórios que o Mitoshi mostra na sua máquina e veja quando ele pergunta ao GitHub, quanto do seu limite usa e o que guarda. -->

Esta página é sobre o `mitoshi serve` na sua própria máquina: quais repositórios ele mostra, quando pergunta ao GitHub, quanto do seu limite do GitHub ele usa e o que guarda. Um [servidor do time](../../guide/06-team-server.md#repository-discovery) encontra os repositórios de cada pessoa que entra.

## Escolha os repositórios

Você vê todos os repositórios que o seu token consegue ver: os seus, aqueles em que você trabalha com outras pessoas e os das suas organizações. Os arquivados e os desativados ficam de fora. O Mitoshi pega os 100 com o push mais recente. Se você perde o acesso a um repositório, ele sai da lista em cerca de cinco minutos.

| Você quer | Inicie o `serve` com |
|---|---|
| Alguns repositórios e nenhum outro | `--discover=false --repo owner/name`, com `--repo` quantas vezes precisar |
| Os repositórios de uma organização | `--org acme`, quantas vezes precisar |
| Mais repositórios, até 200 | `--max-repos 200`. Quando o limite deixa algum de fora, o log avisa |
| Mais um, seja qual for a lista | `--repo owner/name`. Ele não conta para o limite e nunca fica de fora |

Você também pode escolher no navegador, com o Mitoshi rodando:

- **Settings, General, Repositories**: digite `owner/name` e aperte Follow. Um servidor que ainda não segue nada mostra o mesmo formulário no lugar das páginas.
- **Settings, Connections, Organizations**: escolha **Only some** e marque as organizações que quer mostrar. As outras saem das páginas na hora e não são mais lidas. Quando o seu token vê várias e você ainda não escolheu, a Home leva você até lá uma única vez.

O que você segue pelo nome, com `--repo` ou em Settings, sempre fica. `--org` vence a escolha feita no navegador, e a página avisa quando é esse o caso.

Um repositório sem GitHub Actions também aparece na lista e não mostra execuções, porque o GitHub não diz ali se o Actions está ligado. Quando o GitHub recusa um repositório, por exemplo por um nome digitado errado, o topo da página diz qual é e por quê.

## Quando o GitHub é consultado

O Mitoshi pergunta ao GitHub sobre a página que você está olhando. Nada é lido em segundo plano, a não ser uma execução que você segue.

- **Uma página que você já abriu** aparece na hora, mesmo depois de reiniciar, porque fica guardada na sua máquina. Depois o Mitoshi pergunta ao GitHub se algo mudou. Se nada mudou, não custa nada (o GitHub responde `304`, que não conta para o seu limite). Se algo mudou, só isso é lido e trocado na página.
- **Uma página que você abre pela primeira vez** espera pelo GitHub. A barra do topo vai contando, por exemplo "Reading 3 of 12": primeiro as execuções, depois os jobs por trás das esperas e dos custos.
- **Uma execução em andamento** é lida de novo a cada 15 segundos enquanto está na sua tela. Para fechar a página e mesmo assim saber como a execução terminou, [siga essa execução](../../guide/03-the-portal.md#follow-a-run).
- **O que já terminou** nunca é lido de novo, porque não pode mais mudar: os jobs, as etapas e os logs de uma tentativa encerrada.

O botão de atualizar, na barra do topo, pergunta ao GitHub sobre o que está na tela. Se você apertar duas vezes em poucos segundos, a segunda resposta vem da sua máquina. Ao lado dele você pode escolher uma atualização de tempos em tempos; no início ela está desligada. A barra também diz a idade dos dados, por exemplo "Synced 12m ago". A lista dos seus repositórios é lida no início e quando você a atualiza.

### Ler em segundo plano

Com `--sync=background`, ou `polling.sync: background` no arquivo de configuração, o Mitoshi lê todos os seus repositórios de tempos em tempos, mesmo quando ninguém está olhando.

Um orçamento mantém isso sob controle: os repositórios que ele encontrou podem custar no máximo `--api-budget` requisições por hora, 3000 no início. Quanto mais repositórios, mais tempo cada um espera pela sua vez. Com 100 repositórios fica assim:

| O repositório | É lido de novo depois de |
|---|---|
| tem uma execução em andamento | cerca de 12 segundos |
| não tem nenhuma | cerca de 2 minutos |

Para `n` repositórios, a espera é de `n x 3600 / budget` segundos, um décimo disso enquanto há uma execução em andamento, e nunca menor que `--fast` e `--slow`. O que você indicou com `--repo` mantém esses dois tempos e não conta para o orçamento. Um repositório cujos eventos o próprio GitHub envia ao Mitoshi (um webhook) quase não precisa ser lido: veja [fontes de dados](../../guide/22-data-sources.md).

## Quanto do seu limite do GitHub ele usa

O GitHub deixa cada pessoa fazer um certo número de consultas por hora. O Mitoshi usa no máximo 20% disso e deixa o resto para as suas outras ferramentas. Para mudar essa parte, inicie com `--github-budget 30` ou defina `github.budget_percent` no arquivo de configuração.

Só conta o que o próprio Mitoshi perguntou. Quando a parte dele está acabando, ele lê com menos frequência em segundo plano, depois para até a hora virar e mostra as execuções que já tem. Uma página que você abre é sempre lida: só o limite do próprio GitHub pode impedir isso.

### Dê a ele um limite próprio

```sh
mitoshi app create
```

O comando cria uma GitHub App sua, que só pode ler, e uma App tem o próprio limite. Você roda uma vez: o GitHub abre, você aprova, e a chave fica guardada nesta máquina (modo 0600, nunca impressa). Depois instale a App nas suas organizações. O que ela não cobre continua sendo lido com o seu token. Mais em [Deploying mitoshi](../../DEPLOY.md#own-github-app-for-a-local-serve).

## O que fica guardado

O que o Mitoshi leu fica em uma pasta na sua máquina: `~/.local/state/mitoshi/store`, ou `$XDG_STATE_HOME/mitoshi/store` quando você define essa variável. Para usar outra pasta, ou para não guardar nada:

```sh
./mitoshi serve --store file:$HOME/.local/share/mitoshi
./mitoshi serve --store memory
```

Com `memory`, tudo some quando o Mitoshi para. Só um Mitoshi por vez pode usar uma pasta.

Além do histórico, ficam guardados até 256 MB de respostas do GitHub. O que ninguém usa há mais tempo sai primeiro e é pedido de novo quando você abre a página.
