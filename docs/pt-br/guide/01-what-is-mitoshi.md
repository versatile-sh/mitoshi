# O que é o Mitoshi

<!-- description: O que o Mitoshi mostra de uma execução do GitHub Actions, o que ele não faz e de onde vem cada informação. -->

O Mitoshi mostra uma execução do GitHub Actions enquanto ela roda e depois que ela termina. Você vê cada job e cada etapa com a parte do tempo que ocupou, a CPU, a memória e o disco que cada etapa usou, onde a máquina chegou ao limite, se as partes de uma matriz (os shards) estão equilibradas e se uma etapa melhorou ou piorou em relação às execuções anteriores. Os detectores transformam isso em achados, cada um com a evidência, a base de comparação e uma sugestão de correção.

Ele não roda nada por você, não muda seus workflows e não escreve no GitHub, a não ser que você ligue um recurso que faça isso.

## O que você vê

- Um painel ao vivo de execuções, jobs e etapas, com uma estimativa de progresso da etapa em andamento.
- O uso de recursos por etapa, quando o [sampler](../../guide/04-sampler-action.md) roda no job.
- Achados que comparam o **agora** com o **ideal** (por exemplo, o shard mais lento com uma divisão igual).
- As falhas recortadas do log do job, com uma dica para cada uma.
- Os mesmos dados em JSON, em Markdown, no resumo da etapa, em um comentário no pull request ou pelas [ferramentas MCP](../../guide/10-cli-tui-mcp.md).

![Os jobs de uma execução e qual deles espera por qual](../../site/public/shots/canvas-dark-1632.webp)

![Um teste que falhou ao lado da lista, com a imagem que ele esperava e a que apareceu](../../site/public/shots/test-dark-1632.webp)

## Modos

| Modo | Comando | Precisa de |
|---|---|---|
| Consulta leve | `serve`, `watch`, `tui` | Um token do GitHub. Nada nos seus workflows. Execuções, jobs, etapas, a parte de cada uma no tempo, tendências, equilíbrio dos shards |
| Avançado, com o sampler no job | `sample` (iniciado pela [action](../../guide/04-sampler-action.md)) | Uma etapa no seu workflow. Acrescenta CPU, memória, disco e pressão por etapa e o progresso dos testes ao vivo |
| Execuções locais | `run` | Nada. Registra como execuções os comandos que você roda na sua máquina ([guia](../../guide/05-local-runs.md)) |
| Servidor do time | `server` | Um arquivo de configuração, um lugar para guardar os dados e, se você quiser, uma GitHub App ([guia](../../guide/06-team-server.md)) |

## Para onde ir agora

| Você quer | Leia |
|---|---|
| Ver uma execução em cinco minutos | [02 Começar](02-quick-start-local.md) |
| Entender cada página | [03 O painel](../../guide/03-the-portal.md) |
| Usar com um time | [06 Servidor do time](../../guide/06-team-server.md) |
| Ajustar ou ampliar os achados | [08 Configuração](../../guide/08-configuration.md), [09 Detectores](../../guide/09-detectors-and-diagnosis.md) |
