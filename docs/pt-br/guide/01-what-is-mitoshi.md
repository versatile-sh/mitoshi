# O que é o Mitoshi

<!-- description: Um painel de código aberto para o GitHub Actions, que mostra por que uma execução demorou e por que ela falhou. -->

O Mitoshi mostra cada job e cada etapa de uma execução do GitHub Actions, enquanto ela roda e depois que termina: quanto tempo cada um levou, qual deles segurou os outros e quais linhas do log dizem o que quebrou.

Ele não roda nada por você, não muda seus workflows e não escreve nada no GitHub, a não ser que você ligue um recurso que faça isso.

![Uma execução de uma loja online: dez jobs na mesma linha do tempo, e os testes de navegador ocupam a maior parte dela](../../site/public/shots/timeline-dark-1212.webp)

## O que você vê

- **Para onde foi o tempo.** Cada job e cada etapa com a sua parte do tempo: o que rodou, o que esperou por uma máquina e o que veio do cache.
- **Por que uma execução falhou.** As linhas do log que dizem o motivo, separadas do resto, com uma dica para cada falha.
- **Achados.** Um achado é um aviso que diz o que está custando tempo e quanto dá para ganhar, com os números que mostram isso. Por exemplo: uma etapa ocupa 82% do job.
- **Se melhorou ou piorou.** Cada etapa é comparada com as execuções anteriores.
- **Testes que rodam em várias máquinas.** Uma suíte de testes longa costuma ser dividida entre várias máquinas, e a parte de cada máquina se chama shard. A execução espera pelo shard mais lento, então o Mitoshi mostra esse shard ao lado de uma divisão igual.
- **CPU, memória e disco de cada etapa.** Quem mede é o [sampler](04-sampler-action.md), um programa pequeno que roda dentro do job.

Tudo isso você também recebe em JSON, em Markdown, no resumo do job, em um comentário no pull request e, dentro de um agente de código, pelas [ferramentas MCP](../../guide/10-cli-tui-mcp.md).

## Modos

| Você quer | Comando | Precisa de |
|---|---|---|
| Olhar as execuções a partir da sua própria máquina | `serve`, `watch`, `tui` | Um token do GitHub, e nada nos seus workflows |
| Ver também o que cada etapa usou | `sample`, que a [action](04-sampler-action.md) inicia para você | Duas etapas no seu workflow. Elas acrescentam CPU, memória, disco e o andamento dos testes enquanto eles rodam |
| Registrar o que você mesmo roda | `run` | Nada. Os comandos que você roda na sua máquina ficam guardados como execuções ([guia](05-local-runs.md)) |
| Ter um só Mitoshi para o time | `server` | Um arquivo de configuração, um lugar para guardar os dados e, se você quiser, uma GitHub App ([guia](../../guide/06-team-server.md)) |

## Para onde ir agora

| Você quer | Leia |
|---|---|
| Ver suas próprias execuções em poucos minutos | [02 Começar](02-quick-start-local.md) |
| Instalar para um time | [20 Começar (com o time)](20-quick-start-team.md) |
| Entender cada página | [03 O painel](../../guide/03-the-portal.md) |
| Saber o que uma palavra quer dizer | [14 Conceitos](../../guide/14-concepts.md) |
| Ajustar ou ampliar os achados | [08 Configuração](../../guide/08-configuration.md), [09 Detectores](../../guide/09-detectors-and-diagnosis.md) |
