# Validação de ponta a ponta

<!-- description: A matriz de aceite do Mitoshi: cada função, o comando que a comprova e o que se deve ver, só com trabalhos leves. -->

A matriz de aceite do Mitoshi, só com trabalhos leves. As linhas marcadas com **Dispatch** precisam de uma execução do [e2e-synthetic.yml](../../.github/workflows/e2e-synthetic.yml) (só `workflow_dispatch`, cerca de 3 minutos, jobs pequenos); todas as outras rodam de um notebook ou de um servidor provisório e só precisam de um token de leitura (`GITHUB_TOKEN` ou `gh auth login`). Nada de pesado é usado: o workflow sintético dorme, ocupa a CPU por 25 s e segura memória por 20 s.

Compile uma vez, com `go build -o /tmp/mitoshi ./cmd/mitoshi`, e use `/tmp/mitoshi` abaixo.

## O workflow sintético

| Job | O que faz | Detector que tem de disparar |
| --- | --- | --- |
| `shards (1..4)` | `Run shard N` dorme 20 / 25 / 30 / 70 s | `PAR001` no grupo `shards` (o mais lento, cerca de 1,9 vez a média) |
| `burn`, etapa `CPU burn` | um `yes` por núcleo durante 25 s | `RES002` só nessa etapa |
| `burn`, etapa `Memory alloc` | usa memória até 92% ocupada por 20 s | `RES003` só nessa etapa |
| `burn`, etapa `Idle` | `sleep 15` | nenhum |
| `oidc-self-test` | pede um token OIDC para a audiência `mitoshi` e o confere com `e2e/oidccheck` | job verde |
| `go-test-fail`, `lint-fail`, `tsc-fail`, `missing-tool`, `oom-kill`, `flaky`, `failfast` | falham de propósito (entrada `failures`, ligada no início) | a classificação das falhas e o diagnóstico |
| `darwin` | `sleep 10` em `macos-latest` com o sampler | medições coletadas no darwin |

Entradas: `slow=true` acrescenta 20 s ao shard 1; `relay=checkrun` faz o sampler publicar check runs ao vivo.

A etapa da memória mira em 92% ocupada porque o `RES003` dispara a partir de 90% em duas medições seguidas; com 70% ele nunca dispararia. O que ela ocupa tem dois limites, 85% da RAM total e `MemAvailable` menos 8% do total, e ela termina depois de 20 s.

## Matriz de aceite

`<run>` é a execução que você iniciou, e `<slow-run>`, a que foi iniciada com `slow=true`.

| # | O que se comprova | Precisa de | Comando | O que se deve ver |
| --- | --- | --- | --- | --- |
| 1 | Números conhecidos de uma execução pública real | token de leitura | `/tmp/mitoshi analyze https://github.com/versatile-sh/vtc/actions/runs/50322554217 --format json` | `PAR001` para `portability (windows-latest)`, com razão de 2,70 (4 jobs, o mais lento com 822 s, média de cerca de 305 s), e para `portability (macos-15-intel)`, com razão de 2,16 (3 jobs); `REL003` no shard do macOS (1829 s de um timeout de 30 min); nenhum `PAR001` em `test-shard` (1,14) nem em `race` (1,20) |
| 2 | O mesmo, em Markdown | token de leitura | `/tmp/mitoshi analyze <url> --format md` | Os mesmos achados em uma tabela, com as razões em duas casas decimais |
| 3 | A lista de execuções ao vivo | token de leitura | `/tmp/mitoshi serve --repo versatile-sh/vtc --addr 127.0.0.1:7788 --open=false`, depois `curl -s '127.0.0.1:7788/api/runs?repo=versatile-sh/vtc'`, e abra `http://127.0.0.1:7788/` | A lista das execuções recentes em JSON; o painel mostra a mesma lista; o botão de atualizar busca de novo uma execução em andamento (ou inicie com `--sync=background`, e ela se atualiza no intervalo de `--fast`, 3 s) |
| 4 | A porcentagem das etapas ao vivo e os tempos definitivos | **Dispatch** | Com a execução em andamento, abra `http://127.0.0.1:7788/run/versatile-sh/mitoshi/<id>/1` (com o servidor iniciado com `--repo versatile-sh/mitoshi`); depois, `/tmp/mitoshi analyze <run-url> --format json` | Ao vivo: `Run shard 4` cresce até ter a maior parte, e as partes de um job somam cerca de 100%. No fim: as durações das etapas são as da tela do GitHub, com a precisão de um segundo, e as porcentagens definitivas são as calculadas a partir delas |
| 5 | Os detectores disparam só onde se espera | **Dispatch** | `/tmp/mitoshi analyze <run-url> --format json` | `PAR001` no grupo `shards`; `RES002` só em `burn` / `CPU burn`; `RES003` só em `burn` / `Memory alloc`; nenhum `RES002` nem `RES003` em `Idle`, em um job de shard, em `oidc-self-test` ou em `darwin` |
| 6 | Quanto piorou | **Dispatch** duas vezes | Inicie uma vez com `slow=false` (`<run>`) e uma com `slow=true` (`<slow-run>`); depois `/tmp/mitoshi analyze <slow-run-url> --format md` e a ferramenta MCP `compare_runs` com as duas | O shard 1 fica cerca de 20 s mais lento (`Run shard 1` de 20 s para 40 s) e aparece como pior que o histórico; os outros shards e as etapas de `burn` variam só o normal; a razão do `PAR001` cai (de cerca de 1,9 para 1,6 vez) porque a média sobe |
| 7 | O histórico de CPU guardado no armazenamento local em arquivos | **Dispatch** e token de leitura | `/tmp/mitoshi serve --repo versatile-sh/mitoshi --store file:/tmp/mitoshi-store --open=false`, espere a execução terminar, pare, inicie de novo com o mesmo `--store` e então `ls /tmp/mitoshi-store/versatile-sh/mitoshi /tmp/mitoshi-store/versatile-sh/mitoshi/samples` | `runs.jsonl` e `samples/github-<id>-<attempt>.ndjson` existem em `<store>/<owner>/<repo>/`; depois do reinício, `GET /api/trends?repo=versatile-sh/mitoshi` ainda traz a execução, e `GET /api/run/samples` traz as medições de CPU dela |
| 8 | O webhook de empresa com HMAC | servidor provisório | Veja a "Linha 8" | `202 accepted`, `202 accepted`, `401`, `202 duplicate`, uma linha para cada entrega |
| 9 | A conferência do OIDC | **Dispatch** | Job `oidc-self-test` | As linhas `claim iss: pass`, `claim aud: pass`, `claim exp: pass`, `claim repository: pass`, `claim run_id: pass` e `signature RS256: pass` no log; o token nunca aparece nele |
| 10 | A coleta no darwin | **Dispatch** | `/tmp/mitoshi analyze <run-url> --format json`, e abra o job `darwin` | O job tem medições (CPU, memória, disco) e nenhum achado que diga que elas faltam |
| 11 | Teste rápido do MCP | nada | Veja a "Linha 11" | O `initialize` responde com o protocolo e o `serverInfo`; o `tools/list` traz `list_runs`, `get_run`, `analyze_run`, `get_diagnosis`, `get_fix_prompt`, `get_findings`, `compare_runs` |
| 12 | Teste rápido do terminal | token de leitura | `/tmp/mitoshi tui --repo versatile-sh/vtc` | A lista de execuções aparece no terminal, e `q` sai; com `NO_COLOR=1` não há nenhuma cor |
| 13 | O envio para check runs | **Dispatch** com `relay=checkrun` | Abra a aba de checks da execução enquanto ela roda | Um check run para cada job se atualiza ao vivo com o que ele usa; com `relay=none`, nenhum é criado |
| 14 | Os testes dos programas de apoio | CI | `go test ./e2e/...` no job normal do CI | O `oidccheck` recusa audiência, emissor, validade, repositório ou id de execução errados, uma chave desconhecida e uma assinatura inválida; o `webhook-replay` recebe 202, 202, 401 e 202 de repetida de um servidor falso |

### Linha 8: a repetição dos webhooks

Rode um servidor do time provisório com uma configuração descartável (nunca com um segredo de produção):

```sh
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
export MITOSHI_SESSION_KEY="$(openssl rand -hex 32)"
export MITOSHI_CLIENT_SECRET="scratch"
cat > /tmp/mitoshi-server.json <<'JSON'
{
  "listen": "127.0.0.1:8080",
  "public_url": "http://127.0.0.1:8080",
  "store": "file:/tmp/mitoshi-server-store",
  "repos": ["versatile-sh/vtc"],
  "session_key_env": "MITOSHI_SESSION_KEY",
  "github": {"client_id": "scratch", "client_secret_env": "MITOSHI_CLIENT_SECRET", "webhook_secret_env": "MITOSHI_WEBHOOK_SECRET"}
}
JSON
/tmp/mitoshi server --config /tmp/mitoshi-server.json &
go run ./e2e/webhook-replay --url http://127.0.0.1:8080/api/webhook
```

A saída esperada tem uma linha para cada entrega, e o código de saída é 0:

```text
workflow_run valid           HTTP 202 accepted  ok
workflow_job valid           HTTP 202 accepted  ok
workflow_run bad signature   HTTP 401           ok
workflow_run duplicate       HTTP 202 duplicate ok
```

Qualquer `MISMATCH` sai com 1. As entregas em `e2e/webhook-replay/testdata` seguem os exemplos documentados do GitHub e citam `versatile-sh/vtc`, que a lista de repositórios acima aceita. Os contadores `accepted`, `bad_signature` e `duplicate` estão em `mitoshi_webhook_deliveries_total`, no `/metrics`, que um servidor do time recusa sem um token: use um [token de API](AUTH.md#api-tokens) com o escopo `metrics`.

### Linha 11: o teste rápido do MCP

```sh
/tmp/mitoshi mcp <<'RPC'
{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"smoke","version":"1"}}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
RPC
```

O esperado: duas linhas de JSON (o aviso não recebe resposta), a primeira com `result.serverInfo`, a segunda com sete ferramentas.

## O que isto não comprova

- A precisão do sampler diante de um medidor externo: as etapas de carga comprovam a detecção, e não porcentagens exatas.
- Runners Windows: nenhum job do Windows é iniciado, para que o trabalho continue leve.
- O GitHub Enterprise Server: use `--api-url` com um servidor de verdade; a repetição só comprova o caminho do HMAC e o das entregas repetidas.
