# Solução de problemas

<!-- description: O que fazer quando o Mitoshi não inicia, uma página fica vazia, a CPU e a memória não aparecem ou o servidor do time recusa alguém. -->

Procure a mensagem que você vê, ou o que está faltando.

## O Mitoshi não inicia

| Você vê | O que fazer |
|---|---|
| `no GitHub token found` | Rode `gh auth login`. Um `serve` que já está rodando percebe e recomeça. O Mitoshi também aceita um token de `MITOSHI_TOKEN`, `GH_TOKEN` ou `GITHUB_TOKEN`: defina uma delas e inicie o Mitoshi de novo. Sem token e sem `--repo`, o `serve` mostra só as execuções desta máquina |
| `it is already running on http://127.0.0.1:7788` | Abra esse endereço. Para iniciar um segundo, `mitoshi serve --addr 127.0.0.1:0` pega uma porta livre |
| `another program uses 127.0.0.1:7788` | Escolha outra porta com `--addr`; a porta 0 pega uma livre |
| `a non-loopback --addr needs --allow-remote` | No início, só esta máquina alcança o `serve` e o `watch`. Para deixar outras pessoas entrarem, acrescente `--allow-remote` e use o endereço de uma só vez que ele imprime, ou instale um [servidor do time](../../guide/06-team-server.md) |
| A pasta dos dados está em uso | Só um Mitoshi por vez pode usar uma pasta. Pare o outro, ou escolha outra pasta com `--store` |
| Linhas como `file:line: message` | Cada uma aponta um erro no arquivo de configuração. Corrija todos; o [esquema](../../config.schema.json) diz o que pode estar ali |
| `declares external detectors; pass it with --config` | Um arquivo de configuração que o Mitoshi encontra pelo nome nunca inicia outros programas. Se é isso que você quer, indique o arquivo com `--config` |
| `mitoshi tui: stdout is not a terminal` | O `tui` desenha em um terminal. Rode em um, e não em um pipe |
| `say what to show` do `mitoshi tui` | Informe pelo menos um `--repo`, ou o endereço de uma execução |
| `that is not the address of a run` | O endereço tem de ser como `https://github.com/<owner>/<repo>/actions/runs/<id>` |

## Uma página está vazia ou mostra um erro

| Você vê | O que fazer |
|---|---|
| "GitHub did not find `owner/name`" no topo da página | O nome foi digitado errado, ou o seu token não pode ler o repositório. Corrija em Settings, General. Os outros repositórios continuam |
| 404 para um repositório que você consegue abrir no GitHub | O token do Mitoshi não pode ler o repositório. Em um servidor do time, pode ser que `repos` não o inclua, ou que as regras do servidor o recusem |
| `429` com o código `rate_limited` | As requisições que o GitHub permite em uma hora acabaram. Espere os segundos que `retry_after_s` diz. Para precisar de menos, siga menos repositórios, aumente `--slow` ou use uma GitHub App no servidor do time |
| O log de um job responde `409 not_ready` | O GitHub só entrega o log de um job quando o job termina. Espere e carregue de novo |
| Uma requisição da página falha e o terminal não diz nada | Inicie com `--verbose`: ele imprime cada requisição com o resultado |
| "Nothing happens there" ou "Has no workflow" em Settings, Integrations | Nenhum dos dois é um erro. No primeiro caso nada está rodando e ninguém fez push nos últimos 30 minutos, então o Mitoshi espera pelo próximo push. No segundo não há workflow para ler. Veja [fontes de dados](../../guide/22-data-sources.md) |
| Settings não deixa salvar | A página diz por quê: é o arquivo ou o servidor que decide aquela parte. Mude o arquivo, ou veja [configurações](../../guide/23-settings.md) |
| Falta uma execução local | O `mitoshi run` e o `serve` precisam usar o mesmo `--store` (`~/.local/state/mitoshi` quando você não muda nada) |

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
| `403 account link required` | Você entrou pela sua empresa, e o servidor ainda não conhece a sua conta do GitHub. Conecte uma vez em `/auth/link` ([login](../../guide/07-auth-and-access.md)) |
| `too many requests from you` | Você chegou a um dos [limites do servidor](../../SECURITY-MODEL.md#limits-of-a-request). Quando acontece com todo mundo ao mesmo tempo, o proxy na frente do servidor está faltando em `trusted_proxies`, e todas as pessoas contam como um endereço só |
| `/healthz` falha | Confira o endereço do Postgres na configuração e se o papel em `mitoshi_role` existe. O log do servidor diz o que deu errado com o banco de dados |
| Nenhum evento do GitHub chega | O GitHub conta ao servidor sobre cada execução com uma mensagem, um webhook. Olhe as entregas recentes da App no GitHub e confira `public_url`, o segredo do webhook e se `repos` inclui o repositório |
| O GitHub continua sendo consultado sobre um repositório, mesmo com um webhook configurado | Só conta um evento dos últimos 15 minutos. Confira as entregas da App, o segredo e o endereço `<public_url>/api/webhook` |

Respostas curtas para outras perguntas estão nas [perguntas frequentes](24-faq.md). Ainda com problema? Abra uma issue com o comando, o que ele imprimiu (sem o token) e `mitoshi version`. Em um servidor do time, `mitoshi support-bundle` grava um arquivo com o que uma pessoa que mantém o projeto precisa, sem os seus segredos e nomes ([support-bundle](../../guide/10-cli-tui-mcp.md#support-bundle)). Envie esse arquivo em particular, e não na issue.
