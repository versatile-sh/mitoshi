# Perguntas frequentes

<!-- description: Sobre mudanças no workflow, permissões no GitHub, repositórios parados, histórico, agentes, login e atualizações. -->

Respostas curtas, cada uma com a página que traz o detalhe. Para uma mensagem de erro, comece pela [solução de problemas](../../guide/13-troubleshooting.md).

## Uso do Mitoshi

**Preciso mudar meus workflows?**
Não. O modo local lê a API do GitHub com o seu token e mostra durações, equilíbrio dos shards, tendências e falhas sem nada acrescentado a um workflow. Adicione o [sampler](../../guide/04-sampler-action.md) só quando quiser CPU, memória e disco por etapa.

**O que o Mitoshi escreve no GitHub?**
Nada, por padrão. O manifesto da App pede permissões só de leitura. O relay `checkrun` do sampler escreve um check run e precisa de `checks: write`; use o relay `none` ou `otlp` para evitar isso. Veja [segurança e verificação](../../guide/12-security-and-verification.md).

**Por que um repositório mostra Idle ou No Actions?**
Idle quer dizer que nada está rodando, não houve push nos últimos 30 minutos e nenhum navegador está olhando, então o Mitoshi parou de consultá-lo. No Actions quer dizer que o repositório não define workflows. Os dois voltam sozinhos; veja [fontes de dados](../../guide/22-data-sources.md).

**Por que uma etapa não mostra CPU nem memória?**
O sampler não rodou naquele job ou não foi encerrado. Os detectores que precisam de amostras aparecem como pulados em vez de dizer que a execução está saudável. Veja [conceitos](../../guide/14-concepts.md#samples).

**Posso usar sem o GitHub Actions?**
`mitoshi run` registra como execuções locais os comandos, ou um job de um workflow, que você roda na sua máquina, e mostra tudo no mesmo painel. Veja [execuções locais](../../guide/05-local-runs.md).

**Onde fica o meu histórico?**
O `serve` local guarda em `file:$XDG_STATE_HOME/mitoshi/store` por padrão. Um servidor de time usa a memória, um diretório ou o Postgres. Veja [começar](02-quick-start-local.md#keep-history) e [o servidor do time](../../guide/06-team-server.md#storage).

**Como vejo os dados do Mitoshi no Grafana?**
Ligue `exports.prometheus` ou `exports.otlp` e importe o painel de `deploy/grafana`. Veja [exportação](../../EXPORT.md).

## Agentes e IA

**Um agente pode mudar alguma coisa pelo Mitoshi?**
O servidor MCP só lê. Veja [agentes e MCP](../../guide/15-agents.md).

**O assistente está ligado?**
Só se quem opera o servidor ligar. Sem ele, todas as páginas funcionam do mesmo jeito. Veja [o assistente de IA](../../guide/18-ai-assistant.md).

## Servidor do time e segurança

**Quem pode ver qual repositório?**
Uma pessoa só vê um repositório quando o GitHub diz, com o token dela, que ela pode ler, e quando a política permite. A resposta padrão é não. Veja [login e acesso](../../guide/07-auth-and-access.md) e [o modelo de autorização](../../AUTHZ.md).

**Dá para entrar com Okta, Entra, Keycloak ou Google?**
Sim, por qualquer emissor OIDC, com configurações prontas para esses quatro. Cada pessoa também liga um usuário do GitHub. Veja [login e acesso](../../guide/07-auth-and-access.md).

**Como atualizamos?**
Faça um backup do Postgres, coloque no ar a nova imagem ou o novo binário (as migrações rodam no início) e confira `/healthz` e `/readyz`. Veja [atualizações](../../DEPLOY.md#upgrades).

**Existe uma versão para baixar?**
Ainda não há versão publicada. Por enquanto, instale a partir do código; veja [versões](../../guide/16-releases.md) e, mais adiante, [conferir uma versão](../../VERIFY.md).

**Quanto custa o Mitoshi?**
O código tem licença MIT. Rodar custa a máquina e o banco de dados que você escolher.
