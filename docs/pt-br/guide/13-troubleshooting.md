# Solução de problemas

<!-- description: O que fazer quando o Mitoshi não inicia, uma página fica vazia, a CPU e a memória não aparecem ou o servidor do time recusa alguém. -->

Comece com `mitoshi doctor`. Ele [testa](10-cli-tui-mcp.md#doctor) a configuração, o token, o GitHub, o repositório, os dados e o endereço, e diz o que ajuda onde algo está errado. Se ele não acha nada, procure aqui a mensagem que você vê, ou o que está faltando.

## O Mitoshi não inicia

| Você vê | O que fazer |
|---|---|
| O instalador diz `there is no published release yet` e o que falta | Até a primeira versão ele compila o Mitoshi na sua máquina. Instale o que ele pede e rode de novo, ou use um [contêiner](02-quick-start-local.md#other-ways-to-install-it) |
| `mitoshi: command not found` | O programa está em `~/.local/bin` e o seu shell não procura lá. O instalador imprime a linha que muda isso; depois dela, abra um terminal novo |
| `not signed in`, ou `no GitHub token found` | Rode `gh auth login`. Um `serve` que já está rodando percebe e continua sozinho. O Mitoshi também aceita um token de `MITOSHI_TOKEN`, `GH_TOKEN` ou `GITHUB_TOKEN`: defina uma delas e inicie o Mitoshi de novo |
| `GitHub refuses the token` | O token venceu, foi revogado ou não foi copiado inteiro. A mensagem diz qual é o token e como conseguir outro |
| `GitHub cannot be reached from this machine` | Olhe a sua rede. Atrás de um proxy, defina `HTTPS_PROXY`; para o GitHub Enterprise Server, use `--api-url`. Você vê o que já foi lido. Quando a rede volta, a página aberta continua sozinha |
| `it is already running on http://127.0.0.1:7788` | Abra esse endereço. Para iniciar um segundo, `mitoshi serve --addr 127.0.0.1:0` pega uma porta livre |
| `another program uses 127.0.0.1:7788` | Escolha outra porta com `--addr`; a porta 0 pega uma livre |
| `can be reached from other machines. Add --allow-remote` | No início, só esta máquina alcança o `serve` e o `watch`. Para deixar outras pessoas entrarem, acrescente `--allow-remote` e use o endereço de uma só vez que ele imprime, ou instale um [servidor do time](06-team-server.md) |
| O `serve` roda em um contêiner e o navegador não recebe resposta | Ele só escuta dentro do contêiner. Inicie com `--addr 0.0.0.0:7788 --allow-remote`, como em [começar](02-quick-start-local.md#other-ways-to-install-it) |
| A pasta dos dados está em uso | Só um Mitoshi por vez pode usar uma pasta. Pare o outro, ou escolha outra pasta com `--store` |
| Linhas como `file:line: message` | Cada uma aponta um erro no arquivo de configuração. Corrija todos; o [esquema](../../config.schema.json) diz o que pode estar ali |
| `declares external detectors; pass it with --config` | Um arquivo de configuração que o Mitoshi encontra pelo nome nunca inicia outros programas. Se é isso que você quer, indique o arquivo com `--config` |
| `mitoshi tui: this is not a terminal` | O `tui` desenha em um terminal. Para um arquivo ou um pipe, use `mitoshi analyze` |
| `this folder is no git repository; say what to show` do `mitoshi tui` | Ele só conhece o repositório dentro de um clone. Informe `owner/name`, ou uma execução |
| `names no run` | [O que vale como uma execução](10-cli-tui-mcp.md#say-which-run): o endereço ou o número dela, um pull request como `owner/name#12`, ou `owner/name` |
| `GitHub knows no such run or repository, or this token may not see it` | O endereço está errado, ou o token não pode ler esse repositório. `gh auth status` mostra a conta; um repositório privado precisa de um token que possa ler o repositório e as Actions dele |

## Uma página está vazia ou mostra um erro

| Você vê | O que fazer |
|---|---|
| "GitHub did not find `owner/name`" no topo da página | O nome foi digitado errado, ou o seu token não pode ler o repositório. Corrija em Settings, General. Os outros repositórios continuam |
| "The token is not allowed to read the Actions runs of" e um repositório | Um token que você criou precisa do direito de ler Actions, e para aquele repositório. O botão ao lado da frase leva aos seus tokens no GitHub: abra o token, dê esse direito e clique em **Try again** |
| "The single sign-on (SSO) of" uma organização "has not let the token in yet" | Clique em **Allow the token on GitHub**, entre por lá e depois clique em **Try again**. Veja [o login único de uma organização](#the-single-sign-on-of-an-organization) |
| "GitHub does not let the token read the Actions runs of" e um repositório | As palavras que vêm depois são do GitHub e dizem o que a organização exige: outro tipo de token, ou uma rede que ela conhece |
| Faltam as execuções da sua organização | O nome no alto, à esquerda, diz de quem são os repositórios que você está vendo: troque para a organização. Se ela não está nessa lista, pode ser que use [login único](#the-single-sign-on-of-an-organization), ou que fique além [dos 100 com o push mais recente](33-which-repositories-appear.md) |
| "No runs in this range" | Escolha um período maior no alto, à direita. Um repositório sem workflow não tem nenhuma execução; Settings, Integrations diz isso |
| 404 para um repositório que você consegue abrir no GitHub | O token do Mitoshi não pode ler o repositório. Em um servidor do time, pode ser que `repos` não o inclua, ou que as regras do servidor o recusem |
| "This took too long", ou `504` com o código `timed_out` | O GitHub responde devagar, ou um repositório grande está sendo lido pela primeira vez. O que já foi lido fica guardado e a página pergunta de novo sozinha, então você pode esperar. Quando não passa, veja o estado do GitHub e a rede entre o servidor e o GitHub |
| "No answer from GitHub" no lugar de uma página, ou "GitHub did not answer in time" em um bloco | O Mitoshi espera 30 segundos por cada resposta do GitHub e continua tentando. Veja o estado do GitHub e depois, a partir do servidor, se ele alcança o endereço da API: um firewall ou um proxy que derruba a conexão parece igual a um GitHub lento |
| `429` com o código `rate_limited` | As requisições que o GitHub permite em uma hora acabaram. Espere os segundos que `retry_after_s` diz. Para precisar de menos, siga menos repositórios, aumente `--slow` ou use um GitHub App no servidor do time |
| O log de um job responde `409 not_ready` | O GitHub só entrega o log de um job quando o job termina. Espere e carregue de novo |
| Uma requisição da página falha e o terminal não diz nada | Inicie com `--verbose`: ele imprime cada requisição com o resultado |
| "Nothing happens there" ou "Has no workflow" em Settings, Integrations | Nenhum dos dois é um erro. No primeiro caso nada está rodando e ninguém fez push nos últimos 30 minutos, então o Mitoshi espera pelo próximo push. No segundo não há workflow para ler. Veja [fontes de dados](22-data-sources.md) |
| Settings não deixa salvar | A página diz por quê: é o arquivo ou o servidor que decide aquela parte. Mude o arquivo, ou veja [configurações](23-settings.md) |
| Falta uma execução local | O `mitoshi run` e o `serve` precisam usar o mesmo `--store` (`~/.local/state/mitoshi` quando você não muda nada) |

### O login único de uma organização

Uma organização com login único (SSO, também chamado de SAML) só deixa um token entrar depois que você o libera uma vez. Até lá os repositórios dela não aparecem, e tanto o terminal quanto a página **Repositories** dizem de quantas organizações se trata. Quando você indica um repositório dela, a página mostra um botão que leva ao lugar onde você libera o token. Você também pode fazer isso por conta própria:

| O seu token | O que fazer |
|---|---|
| Vem do `gh` | Abra `https://github.com/orgs/<organization>/sso` no navegador e entre, depois rode `gh auth login` de novo |
| Foi criado por você e começa com `ghp_` | Abra [os seus tokens](https://github.com/settings/tokens), escolha **Configure SSO** ao lado dele e depois **Authorize** ao lado da organização |
| Foi criado por você e começa com `github_pat_` | Um token assim pertence a um só dono. Crie outro e escolha a organização como **Resource owner** |

Depois clique em atualizar, no topo da página. Se você entrou de novo com o `gh`, ou usa outro token, inicie o Mitoshi de novo.

## A CPU e a memória não aparecem

Quem mede as duas é o sampler. Ele é um programa pequeno que roda dentro do job, e você o [adiciona ao workflow](04-sampler-action.md).

| Você vê | O que fazer |
|---|---|
| Uma etapa sem CPU, memória ou disco | O sampler não rodou naquele job, ou não foi encerrado: a última etapa tem de ser a action com `command: stop` e `if: always()`. Até lá, as checagens que precisam das medições (RES002 a RES004) aparecem como puladas |
| O sampler avisa sobre `checks: write` | O relay dele, que é o caminho por onde as medições saem do job, é o `checkrun`: ele escreve em um check run no GitHub. Dê essa permissão ao job, ou use o relay `none`, e o Mitoshi lê as medições depois do job |
| Os jobs de uma matriz apagam as medições uns dos outros | Uma matriz inicia o mesmo job várias vezes com valores diferentes. Monte `artifact-suffix` com esses valores, para que cada job tenha um nome próprio |

## Servidor do time

| Você vê | O que fazer |
|---|---|
| `401` em toda chamada | Você não entrou, ou a sua sessão acabou. Entre em `/auth/login` |
| `403 account link required` | Você entrou pela sua empresa, e o servidor ainda não conhece a sua conta do GitHub. Conecte uma vez em `/auth/link` ([login](07-auth-and-access.md)) |
| `too many requests from you` | Você chegou a um dos [limites do servidor](../SECURITY-MODEL.md#limits-of-a-request). Quando acontece com todo mundo ao mesmo tempo, o proxy na frente do servidor está faltando em `trusted_proxies`, e todas as pessoas contam como um endereço só |
| `/healthz` falha | Confira o endereço do Postgres na configuração e se o papel em `mitoshi_role` existe. O log do servidor diz o que deu errado com o banco de dados |
| Nenhum evento do GitHub chega | O GitHub conta ao servidor sobre cada execução com uma mensagem, um webhook. Olhe as entregas recentes do App no GitHub e confira `public_url`, o segredo do webhook e se `repos` inclui o repositório |
| `cannot read the keys that GitHub signs the tokens of jobs with`, no log ou no `503` que um job recebe | É com essas chaves que o servidor confere quem envia medições, e ele não consegue abrir o endereço que o log mostra. Rode `mitoshi auth check` no lugar onde o servidor roda: ele diz se o erro está no nome, na rede ou no certificado. Veja o que o servidor precisa alcançar [sem acesso à internet](../DEPLOY.md#without-internet-access) |
| `certificate signed by unknown authority` | A sua empresa assina ela mesma o certificado daquele endereço. Dê ao servidor [essa autoridade](../DEPLOY.md#certificates-of-your-own-authority) |
| O GitHub continua sendo consultado sobre um repositório, mesmo com um webhook configurado | Só conta um evento dos últimos 15 minutos. Confira as entregas do App, o segredo e o endereço `<public_url>/api/webhook` |

Respostas curtas para outras perguntas estão nas [perguntas frequentes](24-faq.md). Ainda com problema? Abra uma issue com o comando, o que ele imprimiu (sem o token) e `mitoshi version`. Em um servidor do time, `mitoshi support-bundle` grava um arquivo com o que uma pessoa que mantém o projeto precisa, sem os seus segredos e nomes ([support-bundle](10-cli-tui-mcp.md#support-bundle)). Envie esse arquivo em particular, e não na issue.
