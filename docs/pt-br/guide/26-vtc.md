# vtc

<!-- description: O vtc divide suítes de teste entre máquinas. O Mitoshi lê os registros dele, mostra cache e testes instáveis e devolve os tempos que equilibram os shards. -->

O [vtc](https://github.com/versatile-sh/vtc) é uma ferramenta que roda testes e divide uma suíte entre várias máquinas; a parte de cada máquina se chama shard. Ele escreve um registro com versão para cada execução ou shard do CI: `.vtc/runs/<id>/run.json`, esquema `vtc.run/1` (o antigo `shinsoku.run/1` também é lido). O registro tem o que um painel precisa e nunca um comando ou o valor de uma variável de ambiente: por teste, o resultado, o tempo, se veio do cache de testes, as novas tentativas e a marca de instável; por execução, a CPU, o pico de memória, quantas vezes o cache serviu ou não, o tempo que ele economizou e as dicas do próprio vtc. O Mitoshi lê esses registros sem nenhuma mudança no vtc.

## Envie os registros

Envolva o job que roda o vtc com a [action do sampler](04-sampler-action.md). Estas são as duas linhas que importam; mais nada é necessário:

```yaml
steps:
  - uses: actions/checkout@v4
  - uses: versatile-sh/mitoshi/action@<commit-sha>
  - run: vtc test --shard ${{ matrix.shard }} --plan plan.json
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
      artifact-suffix: shard-${{ matrix.shard }}
```

No `stop`, o sampler copia os registros escritos durante o job (`.vtc/runs/*/run.json` na pasta de trabalho, mais novos que o início do job, no máximo 16 registros e 32 MiB, só arquivos comuns) para o artefato `mitoshi-samples-<suffix>` dele, em `vtc/<run id>/run.json`. Defina `vtc-records: "false"` na etapa do `stop` para deixá-los de fora. O artefato continua valendo por 7 dias.

O servidor lê o artefato uma vez por execução, como um relatório JUnit, e guarda no cache o que encontrou. Um registro com outro esquema é ignorado, com uma linha de depuração no log; um registro com mais de 8 MiB, um malformado ou um caminho inseguro dentro do arquivo também são ignorados. Os números são limitados e o texto é cortado, então um registro hostil não consegue fazer um relatório crescer.

## O que o Mitoshi mostra

| Onde | O que vem dos registros |
|---|---|
| **Tests** (Insights) | Os testes dos registros se juntam aos do JUnit e contam uma vez quando os dois citam o mesmo teste. Um selo `vtc` marca um teste lido de um registro. Os testes vindos do cache ficam fora do tempo de costume e das 5% mais lentas. A lista de instáveis ganha uma coluna **Retries**. A nota do bloco diz, por exemplo, `vtc cache 82% hit, 1m 12s saved` |
| **Flaky** | Um teste que o vtc marcou como `flaky` (falhou e depois passou ao rodar de novo) é um sinal exato de instabilidade para a execução dele; as comparações por commit continuam como reserva |
| **Achados** | As dicas do vtc viram achados `VTC001`: um por tipo e assunto em uma execução, no máximo 10, com o impacto que o vtc estimou como economia. Veja o [catálogo de detectores](09-detectors-and-diagnosis.md) |
| `GET /api/tests` | Os totais do `vtc` (registros, taxa de acerto do cache, tempo economizado, CPU, pico de memória) e os conjuntos de shards com o equilíbrio deles (o shard mais lento sobre a média dos shards de uma execução) |
| MCP `get_test_profile` | O mesmo para um agente, de um repositório e, se quiser, de um teste ou pacote |

## Acompanhe uma suíte de navegador

`vtc spec test --shard <i>` escreve uma linha em `.vtc/spec/<i>/progress.ndjson` quando uma spec começa e quando termina. Indique esse arquivo no sampler, e a aba Tests da execução mostra cada spec assim que ela termina, sem nenhum reporter para acrescentar:

```yaml
- uses: versatile-sh/mitoshi/action@<commit-sha>
  with:
    relay: otlp
    endpoint: https://mitoshi.example.com
    progress-file: .vtc/spec/${{ matrix.shard }}/progress.ndjson
```

[Testes de navegador](27-end-to-end-tests.md#while-the-suite-runs) tem o workflow inteiro e o que a aba mostra. Os resultados do shard vêm da pasta de registro dele, enviada como artefato.

## Devolva os tempos ao vtc

O vtc equilibra os shards a partir de um arquivo de tempos (`--times`, no início `.vtc/times.json`). O Mitoshi consegue montar um a partir dos registros das últimas 20 execuções concluídas de uma branch: o tempo de costume de cada pacote e teste, no mesmo formato que o vtc escreve, então o vtc o lê sem mudanças.

O workflow não precisa guardar nenhum segredo: o job pede ao GitHub o próprio token OIDC, com a audiência do seu servidor (`mitoshi` no início, o `oidc.audience` do servidor), e o envia como bearer.

```yaml
permissions:
  contents: read
  id-token: write

steps:
  - uses: actions/checkout@v4
  - name: Fetch the vtc timings
    run: |
      mkdir -p .vtc
      token="$(curl -fsS -H "Authorization: Bearer $ACTIONS_ID_TOKEN_REQUEST_TOKEN" \
        "$ACTIONS_ID_TOKEN_REQUEST_URL&audience=mitoshi" | jq -r .value)"
      curl -fsS -H "Authorization: Bearer $token" \
        "$MITOSHI/api/tests/timings?repo=$GITHUB_REPOSITORY&branch=main" > .vtc/times.json
  - run: vtc plan unit --shards 4
```

- `repo` é obrigatório e tem de ser um que quem chama pode ler: as mesmas checagens da lista de execuções (`read_runs` e o acesso de leitura da própria pessoa no GitHub). Um repositório que quem chama não pode ler responde `404`.
- `branch` limita as execuções a uma branch; deixe de fora para todas. `step` fica só com os registros de uma tarefa do vtc e põe o nome dela no arquivo; o vtc ignora um arquivo que cita outra etapa.
- Um teste que veio do cache do vtc não traz tempo e não é exportado. Uma unidade que falhou em algumas execuções recebe o tempo das execuções em que passou.
- A resposta é `application/json` com `Cache-Control: no-store`, e o cabeçalho `X-Timing-Records` conta os registros usados. Sem registros, ela é um arquivo vazio e válido, então a etapa nunca quebra uma pipeline.
- **O token OIDC do job.** O mesmo verificador, emissor e audiência do envio do sampler. O token abre só o repositório que está no campo `repository` dele: `repo` tem de ser igual (sem diferenciar maiúsculas) e estar na lista permitida do servidor, senão a resposta é `404`; um token ruim, expirado ou com outra audiência recebe `401`. Ele só lê, não abre mais nada, tem um limite por repositório (`429`), e cada uso é auditado como `timings.oidc`, com o id da execução. Funciona em um servidor que tem login e o verificador de OIDC do Actions (o mesmo do envio do sampler) ligado.
- **Uma pessoa conectada.** O cookie de sessão, ou `Authorization: Bearer` com a sessão que `mitoshi login --server` salva (`~/.config/mitoshi/keyring/<server>.json`, por até 12 horas), continua funcionando com as checagens da lista de execuções.
