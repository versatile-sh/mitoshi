# Perguntas frequentes

<!-- description: Sobre mudanças no workflow, permissões no GitHub, repositórios parados, histórico, agentes, login e atualizações. -->

Respostas curtas, cada uma com a página que diz mais. Para uma mensagem de erro, comece pela [solução de problemas](13-troubleshooting.md).

## Uso do Mitoshi

**Preciso fazer login?**
Na sua máquina, não: o `mitoshi serve` não pede conta nem senha. Quando ele pode agir no GitHub ou responde a outras máquinas, imprime um link que deixa um navegador entrar por 30 dias. Só um [servidor do time](06-team-server.md) com uma forma de entrar configurada tem página de login. Veja [login e acesso](07-auth-and-access.md).

**Preciso mudar meus workflows?**
Não. O Mitoshi lê as execuções no GitHub com o seu token e mostra quanto tempo tudo levou, o que esperou, como isso mudou com o tempo e por que uma execução falhou. Só para ver a CPU, a memória e o disco de cada etapa você adiciona o [sampler](04-sampler-action.md), um programa pequeno que mede isso dentro do job.

**O que o Mitoshi escreve no GitHub?**
Nada, a não ser que você peça. Um GitHub App diz no manifesto dele, o arquivo a partir do qual ele é criado, o que pode fazer, e o do Mitoshi só pede leitura. O sampler escreve no GitHub em um caso: quando você deixa que ele envie as medições por um check run (`relay: checkrun`), o que precisa de `checks: write`. Com `relay: none` ou `relay: otlp` ele não escreve. Veja [segurança e verificação](12-security-and-verification.md).

**Por que um repositório diz "Nothing happens there" ou "Has no workflow"?**
No primeiro caso nada está rodando, ninguém fez push nos últimos 30 minutos e ninguém está com a página aberta, então o Mitoshi parou de perguntar ao GitHub sobre ele. No segundo o repositório não tem nenhum workflow. Os dois mudam sozinhos no próximo push; veja [fontes de dados](22-data-sources.md).

**Por que uma etapa não mostra CPU nem memória?**
O sampler não rodou naquele job, ou não foi encerrado no fim. As checagens que precisam das medições dele aparecem como puladas, para que a execução não seja chamada de saudável por engano. Veja [conceitos](14-concepts.md#samples).

**O que é um shard?**
Uma parte de uma suíte de testes dividida entre várias máquinas, para que as partes rodem ao mesmo tempo. A execução espera pela mais lenta. O Mitoshi mostra essa parte ao lado de uma divisão igual: veja [resultados dos testes](27-end-to-end-tests.md).

**Posso usar sem o GitHub Actions?**
Sim, para o que você mesmo roda. O `mitoshi run` guarda como execução um comando, ou um job de um arquivo de workflow, que roda na sua máquina, e mostra tudo nas mesmas páginas. Veja [execuções locais](05-local-runs.md).

**Onde fica o meu histórico?**
Na sua máquina, em `~/.local/state/mitoshi/store`, quando você usa o `serve`. Um servidor do time guarda na memória, em uma pasta ou no Postgres. Veja [o que fica guardado](33-which-repositories-appear.md#what-is-kept) e [o servidor do time](06-team-server.md#storage).

**Como eu removo?**
Apague o programa e duas pastas: `rm ~/.local/bin/mitoshi` e `rm -rf ~/.local/state/mitoshi ~/.config/mitoshi`. Não sobra nenhum serviço nem nada nos seus repositórios. Veja [como remover](02-quick-start-local.md#remove-it).

**Como vejo os dados do Mitoshi no Grafana?**
Ligue `exports.prometheus` ou `exports.otlp` e importe o painel de `deploy/grafana`. Veja [exportação](../EXPORT.md).

## Agentes e IA

**Um agente pode mudar alguma coisa pelo Mitoshi?**
Não. Um agente lê pelo servidor MCP do Mitoshi, e esse servidor só responde perguntas. Veja [agentes e MCP](15-agents.md).

**O assistente está ligado?**
Só se a pessoa que cuida do servidor ligar. Sem ele, todas as páginas funcionam do mesmo jeito. Veja [o assistente de IA](18-ai-assistant.md).

## Servidor do time e segurança

**Quem pode ver qual repositório?**
Uma pessoa só vê um repositório quando o GitHub diz que ela pode ler e as regras do servidor também permitem. Até os dois dizerem sim, a resposta é não. Veja [login e acesso](07-auth-and-access.md) e [o modelo de autorização](../AUTHZ.md).

**Dá para entrar com Okta, Entra, Keycloak ou Google?**
Sim. Esses quatro já vêm preparados, e qualquer outro provedor que fale OIDC também funciona. Cada pessoa também conecta um usuário do GitHub. Veja [login e acesso](07-auth-and-access.md).

**Como atualizamos?**
Faça um backup do Postgres, inicie a nova imagem ou o novo programa (ele muda o banco de dados sozinho quando inicia) e confira `/healthz` e `/readyz`. Veja [atualizações](../DEPLOY.md#upgrades).

**Existe uma versão para baixar?**
Ainda não há versão publicada. Até lá, o instalador compila o código mais novo na sua máquina; veja [como começar](02-quick-start-local.md), [versões](16-releases.md) e, mais adiante, [conferir uma versão](../VERIFY.md).

**Quanto custa o Mitoshi?**
Nada: o código tem licença MIT. Você paga a máquina e o banco de dados em que ele roda.
