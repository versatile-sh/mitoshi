# Execuções locais

<!-- description: Rode comandos ou um job de um workflow na sua máquina com mitoshi run e veja tudo no mesmo painel. -->

O `mitoshi run` roda um comando na sua máquina e guarda isso como uma execução. Você vê nas mesmas páginas das execuções do GitHub Actions: quanto tempo cada etapa levou, quanta CPU e memória ela usou e se melhorou ou piorou. Nada sai de `127.0.0.1`.

## Um comando

```sh
mitoshi run -- go test ./...
mitoshi run --name unit -- make test
```

O comando roda sem um shell. A saída dele chega ao seu terminal sem mudança, e o `mitoshi run` termina com o código de saída do comando. A execução fica guardada como o repositório `local/<name>`, em que o nome é o do seu repositório git ou, fora do git, o da pasta. Ela tem um job com uma etapa.

## Várias etapas

```sh
mitoshi run --name ci \
  --step "build=go build ./..." \
  --step "test=go test ./..." \
  --step "lint=golangci-lint run"
```

As etapas rodam uma depois da outra em um shell (`sh -c`, ou `cmd /C` no Windows). A primeira que falha encerra a execução, e as seguintes ficam guardadas como puladas.

## Um job de um arquivo de workflow

```sh
mitoshi run --workflow .github/workflows/ci.yml --job test
```

- As etapas com `run:` são executadas. As etapas com `uses:` são puladas, e também uma etapa cujo `if:` diga qualquer coisa que não seja `success()`, `always()` ou `true`.
- `env`, `working-directory`, `defaults.run` e `shell: bash|sh` funcionam como no GitHub.
- Uma matriz, que inicia o mesmo job várias vezes com valores diferentes, não é desdobrada.
- `${{ env.X }}` é preenchido. Toda outra expressão fica vazia, `secrets` também, e um aviso diz isso.
- Sem `--job`, o arquivo precisa ter exatamente um job.
- Um erro no arquivo é apontado pela linha. Âncoras e aliases do YAML (`&name`, `*name`) não são lidos.

## A partir do act

O [act](https://github.com/nektos/act) roda workflows em contêineres na sua máquina. O Mitoshi consegue ler o que ele imprime:

```sh
act --json | mitoshi run --from-act -
```

A CPU e a memória não são medidas nessas execuções.

## Veja as execuções

```sh
mitoshi serve --open
```

Abra **Runs**, Local (`g` e depois `m`). O `serve` encontra as execuções locais sozinho, então você não precisa de `--repo`. Enquanto o `run` trabalha, a página aberta mostra o andamento. Quando o `serve` está rodando, o `mitoshi run` termina com o endereço da execução.

## Opções

| Opção | Padrão | Significado |
|---|---|---|
| `--name` | | Nome do job nas páginas |
| `--step` | | `name=command`, quantas vezes precisar |
| `--workflow`, `--job` | | Arquivo do workflow e id do job |
| `--from-act` | | Um arquivo com a saída de `act --json`, ou `-` para ler do pipe |
| `--store` | `file:$XDG_STATE_HOME/mitoshi` (`~/.local/state/mitoshi`) | Onde ficam as execuções e as medições delas |
| `--server` | `http://127.0.0.1:7788` | O servidor local que mostra as medições enquanto o comando roda. Ele precisa estar nesta máquina |
| `--ingest-token` | `$MITOSHI_INGEST_TOKEN`, depois o arquivo deixado pelo servidor na porta de `--server` | Token do servidor local |
| `--interval` | `2s` | Tempo entre duas medições |
