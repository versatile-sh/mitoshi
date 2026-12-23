# Fontes de dados e integrações

<!-- description: Como o Mitoshi lê cada repositório, por consultas ao GitHub ou por webhook, quanto isso gasta do seu limite e como ligar os eventos. -->

Um `serve` local lê o GitHub para a página que você abre, pelo botão de atualizar e no intervalo de atualização que você escolher, e nunca por conta própria, a não ser que você o inicie com `--sync=background`. Uma página já lida antes aparece na hora, vinda do armazenamento, e é conferida em seguida. O servidor do time faz o contrário: primeiro os webhooks, mais uma conferência de tempos em tempos. Os estados abaixo descrevem os dois casos em que o servidor lê sozinho, o servidor do time e um `--sync=background` local. Quais repositórios um `serve` local mostra, e quanto do seu limite do GitHub ele pode usar, está em [quais repositórios aparecem](33-which-repositories-appear.md).

O Mitoshi lê uma execução consultando a API do GitHub ou a partir da entrega de um webhook, que é uma mensagem que o próprio GitHub envia. O que você vê é igual; o que isso gasta do seu limite do GitHub, não. **Settings, Integrations** (`/settings/integrations`) diz, em **How each repository is read**, o que acontece com cada um agora.

## Os quatro estados

| Estado | A página diz | Significado | O que o Mitoshi faz |
|---|---|---|---|
| **Active** (ativo) | GitHub is asked every 15 seconds | O repositório tem workflows e atividade recente | Consulta a cada `polling.fast_s` (3 s) enquanto há uma execução em andamento. Quando nada roda, o intervalo dobra de `polling.slow_s` (15 s) até `polling.idle_max_s` (300 s), ou até 60 s enquanto há um navegador acompanhando. Qualquer mudança recomeça a conta |
| **Webhook** | GitHub sends its events | Uma entrega conferida chegou dentro da janela (`polling.hook_window_s`, 15 minutos no início) | Para de consultar a lista de execuções. Uma conferência de segurança lista as execuções a cada `polling.reconcile_s` (600 s no início) |
| **Idle** (parado) | Nothing happens there | Nenhuma execução em andamento, nenhum push nos últimos 30 minutos e nenhum navegador acompanhando | Dorme. Só pergunta ao GitHub o horário do último push e acorda com um push novo |
| **No Actions** (sem Actions) | Has no workflow | O repositório não define nenhum workflow | Não consulta execuções; confere de novo se há workflows a cada 6 horas, depois de um push ou quando alguém clica em atualizar |

Um repositório continua ativo, a não ser que o Mitoshi saiba que ele está parado ou que não tem workflows. Toda consulta usa ETags, então uma resposta sem mudança é uma requisição condicional que não custa nada, e as consultas param por um minuto enquanto restam menos de 100 requisições do limite.

Em um servidor que só lê quando alguém pede, a página diz "Read when you open a page or refresh". Cada linha também diz quantas requisições do seu limite do GitHub o repositório usou na última hora; a dica dela conta as perguntas que não tinham novidade e não gastaram nada, e as respostas que vieram do armazenamento. Um repositório que espera porque restam poucas requisições diz isso e fica no topo.

## Primeiro o webhook, e as consultas como reserva

Um webhook é o caminho barato, então um repositório com um webhook saudável é lido pelas entregas e só consultado na conferência lenta de segurança. O Mitoshi passa cada repositório de um caminho ao outro sozinho:

- Uma entrega conferida faz do repositório um **Webhook** e abre uma janela de `polling.hook_window_s` (900 s no início, de 1 a 3600).
- Dentro da janela, a lista de execuções não é consultada; a única consulta é a conferência a cada `polling.reconcile_s`.
- Quando nenhuma entrega chega durante a janela inteira, o repositório volta a **Active** ou **Idle** e as consultas recomeçam no ritmo normal. A próxima entrega o leva de volta.

```yaml
polling: { reconcile_s: 600, hook_window_s: 900 }
```

## A saúde do webhook

**Events from GitHub**, em GitHub, diz se os eventos estão ligados, quantos foram aceitos e quantos foram recusados desde que o servidor iniciou. Em **How each repository is read** dois problemas ficam no topo, cada um com o motivo: o último evento chegou há muito tempo, então o GitHub voltou a ser consultado (`stale`), e o GitHub assina os eventos com um segredo diferente do que o servidor tem, então eles são recusados (`misconfigured`). Os mesmos dados estão em `GET /api/integrations/webhooks` e na ferramenta MCP `get_webhook_health` ([agentes e MCP](15-agents.md)). As contagens recomeçam quando o servidor reinicia.

## Registre o webhook em Settings

Um administrador (`admin_settings`) pode registrar ou conferir o webhook de um repositório sem sair da página. **Set up events**, na linha do repositório, cria o webhook, ou reescreve o segredo, os eventos e a marca de ativo daquele que já aponta para este servidor, e depois pede ao GitHub que mande um teste. Um repositório cujos eventos chegam tem **Check events** no lugar: ele só lê o webhook e diz se está ligado, se envia todos os eventos e o que a última entrega respondeu.

Um webhook configurado há mais tempo pode não enviar tudo o que o Mitoshi lê hoje. A linha dele diz isso, por exemplo "GitHub sends its events, the last one 10 min ago, but no reviews.", e tem **Add events**, que acrescenta o que falta. Até lá, um pull request aberto mostra uma revisão na próxima consulta ao GitHub, e não na hora. Para saber disso, o servidor lê o webhook de um repositório uma vez depois de cada início, quando um administrador abre a página. O webhook de uma organização e o do GitHub App não são conferidos: os eventos deles são mudados no GitHub.

- O servidor precisa de um segredo de webhook e de uma credencial do GitHub que possa gerenciar webhooks: um token com `admin:repo_hook` (`admin:org_hook` para uma organização), ou um GitHub App com a permissão de ler e escrever Webhooks. Sem ela, o GitHub responde `404` e a página diz qual permissão falta. Um servidor sem uma credencial dessas não mostra botões e diz que os eventos são configurados no GitHub.
- O endereço que recebe os eventos é `<public_url>/api/webhook`. Um `serve` local não tem endereço público, então a página tem um campo para um, **Address for GitHub**; ele é usado no pedido e não é guardado.
- O segredo vai para o GitHub e nunca é mostrado nem escrito em um log. Cada configuração e cada conferência fica no registro de auditoria (`webhook.setup`, `webhook.setup.done`, `webhook.setup.failed`, `webhook.verify`).

## Passar um repositório para webhooks à mão

- Servidor do time: registre o App com o endereço de webhook `<public_url>/api/webhook` e o inscreva em `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` e `membership`. Veja [registrar o GitHub App](../DEPLOY.md#registering-the-github-app).
- `serve` local: defina `MITOSHI_WEBHOOK_SECRET` (pelo menos 16 bytes) antes de iniciar e encaminhe as entregas com `gh webhook forward`. O repositório volta às consultas 15 minutos depois que o encaminhamento para. Veja [webhooks para um serve local](../DEPLOY.md#webhooks-for-a-local-serve).

## Modo local com gh webhook forward

```sh
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo o/r
gh webhook forward --repo=o/r --events=workflow_run,workflow_job,check_run,pull_request,pull_request_review,push \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

- Inicie o `serve` com o segredo definido (pelo menos 16 bytes), senão o endereço responde `404`. O caminho de entrada é `/api/webhook`, e a porta é aquela em que o `serve` escuta (`7788` no início).
- A página aberta de uma execução ou de um pull request continua sozinha enquanto as entregas chegam: um job que começa ou termina, um título novo, uma revisão. O Mitoshi não pergunta nada ao GitHub sobre o que uma entrega já diz.
- O comando cria um webhook temporário no repositório, e o GitHub o remove quando o comando termina. Ele precisa de direitos de administrador no repositório.
- Para testar o endereço sem o GitHub, refaça as entregas gravadas: [E2E, passo 8](../E2E.md#8-webhooks-and-the-team-server).

Uma entrega que falta ou falhou é avisada pelo detector `OPS001`. Sem um App, isso é deduzido pelos horários e marcado como `inferred`.

## O que mais a página mostra

| Parte | Conteúdo |
|---|---|
| Clientes de IA | O que dar a um cliente para que ele leia o Mitoshi por MCP, para cada cliente; os clientes que perguntaram, com a última pergunta de cada um; e o que um cliente pode perguntar, que é o conjunto só de leitura descrito em [agentes e MCP](15-agents.md) |
| GitHub | O App com que este servidor se identifica (id e instalação), ou que ele usa um token, o estado dos eventos e o endereço para onde o GitHub os envia |
| Destinos | Quantos lugares ficam sabendo de uma execução (`sinks` no arquivo de configuração), com o caminho para a página [Alerting](21-alerting.md) |

Settings, **Connections**, Tokens mostra de onde vem o token do GitHub, o limite dele e o token de envio do sampler. Os valores dos tokens nunca são mostrados.

Veja também os [conceitos](14-concepts.md#data-sources-polling-and-webhooks) e as [execuções locais](05-local-runs.md).
