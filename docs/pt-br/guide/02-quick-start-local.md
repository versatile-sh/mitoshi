# Começar (na sua máquina)

<!-- description: Veja as suas próprias execuções no navegador, em 127.0.0.1:7788, em poucos minutos. -->

São três passos: compilar, entrar no GitHub e iniciar. Você precisa de Go 1.27, pnpm e uma conta do GitHub que possa ler o repositório.

## 1. Compile

Ainda não há versão publicada, então você compila a partir do código:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go build ./cmd/mitoshi
```

A terceira linha gera as páginas que você vê no navegador. O instalador, `curl -fsSL mitoshi.versatile.sh/install | sh`, deixa essas páginas de fora até a primeira versão ([Versões](../../guide/16-releases.md)).

## 2. Entre no GitHub

Com a CLI do GitHub, basta um comando:

```sh
gh auth login
```

Sem ela, dê ao Mitoshi um token que possa ler Actions e pull requests:

```sh
export GH_TOKEN=...
```

O token fica dentro do programa e nunca chega ao navegador.

## 3. Inicie

```sh
./mitoshi serve --open
```

O navegador abre, e o terminal diz o que você vai ver nele:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

Só esta máquina consegue abrir a página. Para ver um repositório e nenhum outro, inicie com `./mitoshi serve --open --discover=false --repo owner/name`. Como escolher repositórios e organizações, e quanto do seu limite do GitHub o Mitoshi usa, está em uma página própria: [quais repositórios aparecem e como o GitHub é lido](33-which-repositories-appear.md).

## 4. Dê uma olhada

A **Home** começa pelo que falhou e continua falhando. **Runs**, no menu da esquerda, lista as execuções de todos os seus repositórios. Abra uma delas:

- **Pipeline** mostra os jobs na mesma linha do tempo: o que rodou, o que esperou e o que mais demorou.
- **Failures** mostra as linhas do log que dizem por que um job falhou.
- **Insights** diz o que custa mais tempo, com os números que mostram isso.

Aperte `?` para ver os atalhos do teclado. [O painel](../../guide/03-the-portal.md) explica cada página.

## E agora

| Você quer | Faça assim |
|---|---|
| Ver a CPU e a memória de cada etapa | Adicione o [sampler](04-sampler-action.md), um programa pequeno que mede as duas dentro do job |
| Abrir uma execução pelo endereço dela | `./mitoshi watch <run-url>` |
| Ficar no terminal | `./mitoshi tui --repo owner/name` |
| Receber uma execução em texto | `./mitoshi analyze <run-url> --format md` |
| Usar o GitHub Enterprise Server | `./mitoshi serve --api-url https://ghes.example.org/api/v3` |
| Guardar o histórico em outro lugar, ou não guardar | [O que fica guardado](33-which-repositories-appear.md#what-is-kept) |
| Instalar para um time | [Começar (com o time)](20-quick-start-team.md) |

Algo não funciona? Veja a [solução de problemas](13-troubleshooting.md).
