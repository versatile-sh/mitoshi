# Começar (na sua máquina)

<!-- description: Veja as suas próprias execuções no navegador, em 127.0.0.1:7788, em poucos minutos. -->

São três passos: instalar, entrar no GitHub e iniciar. Alguns minutos depois você lê por que a sua última execução falhou.

## 1. Instale

```sh
curl -fsSL https://mitoshi.versatile.sh/install | sh
```

Ainda não há versão publicada, então o instalador busca o código mais novo e o compila na sua máquina. Isso leva alguns minutos e precisa do [Go 1.21](https://go.dev/dl) ou mais novo e do [Node 22.18](https://nodejs.org) ou mais novo. Quando falta alguma coisa, ele diz o quê antes de começar. Funciona no Linux e no macOS e não precisa de sudo. Para o Windows, ou sem Go e Node, use uma das [outras formas de instalar](#other-ways-to-install-it).

Você recebe um arquivo só, `~/.local/bin/mitoshi`. Quando o seu shell não procura nessa pasta, o instalador imprime a linha que muda isso. Para atualizar depois, rode o mesmo comando de novo.

## 2. Entre no GitHub

Com a CLI do GitHub, basta um comando. Quem já trabalha com o `gh` já entrou:

```sh
gh auth login
```

Sem ela, crie um token. [Esta página do GitHub](https://github.com/settings/personal-access-tokens/new?name=Mitoshi&actions=read&contents=read&pull_requests=read) já vem preenchida com o que o Mitoshi lê: Actions, Contents e pull requests. Escolha **All repositories** nela e depois:

```sh
export MITOSHI_TOKEN=...
```

Contents serve para um único arquivo, o do workflow: sem ele, uma pipeline não mostra as linhas entre os jobs. Um token desses lê os repositórios de um dono só, você ou uma organização. Para ver mais de um, entre com o `gh`. O token fica dentro do programa e nunca chega ao navegador.

## 3. Inicie

```sh
mitoshi serve --open
```

O navegador abre, e o terminal diz o que você vai ver nele:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

Só esta máquina consegue abrir a página. O que ele leu fica guardado, então na próxima vez tudo aparece na hora.

Para ver um repositório e nenhum outro, inicie com `mitoshi serve --open --discover=false --repo owner/name`. Como escolher repositórios e organizações, e quanto do seu limite do GitHub o Mitoshi usa, está em uma página própria: [quais repositórios aparecem e como o GitHub é lido](33-which-repositories-appear.md).

## 4. Veja por que uma execução falhou

A **Home** começa pelo que falhou e continua falhando. Clique em uma dessas execuções: **Why it failed** mostra as linhas do log que dizem o motivo, e o que fazer.

Não apareceu nada? O nome no alto, à esquerda, diz de quem são os repositórios que você está vendo: troque para a sua organização. Depois escolha um período maior no alto, à direita.

Uma execução aberta tem mais a dizer:

- **Pipeline** mostra os jobs na mesma linha do tempo: o que rodou, o que esperou e o que mais demorou.
- **Insights** diz o que custa mais tempo, com os números que mostram isso.

**Runs**, no menu da esquerda, lista as execuções de todos os seus repositórios. Aperte `?` para ver os atalhos do teclado. [O painel](03-the-portal.md) explica cada página.

## E agora

| Você quer | Faça assim |
|---|---|
| Ver a CPU e a memória de cada etapa | Adicione o [sampler](04-sampler-action.md), um programa pequeno que mede as duas dentro do job |
| Abrir uma execução pelo endereço dela | `mitoshi watch <run-url>` |
| Ficar no terminal | `mitoshi tui --repo owner/name` |
| Receber uma execução em texto | `mitoshi analyze <run-url> --format md` |
| Usar o GitHub Enterprise Server | `mitoshi serve --api-url https://ghes.example.org/api/v3` |
| Guardar o histórico em outro lugar, ou não guardar | [O que fica guardado](33-which-repositories-appear.md#what-is-kept) |
| Instalar para um time | [Começar (com o time)](20-quick-start-team.md) |

Algo não funciona? Veja a [solução de problemas](13-troubleshooting.md).

## Outras formas de instalar

**À mão**, também no Windows, com Go, Node e pnpm:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go install ./cmd/mitoshi
```

A terceira linha gera as páginas que você vê no navegador. A última coloca o programa em `~/go/bin`; o seu shell precisa procurar lá.

**Em um contêiner**, só com o Docker:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
docker build -f deploy/Dockerfile --target source -t mitoshi:local .
docker run --rm -p 127.0.0.1:7788:7788 -e MITOSHI_TOKEN mitoshi:local serve --addr 0.0.0.0:7788 --allow-remote
```

Ele precisa do token do passo 2 em `MITOSHI_TOKEN`; com o `gh`, é `export MITOSHI_TOKEN=$(gh auth token)`. Abra o endereço que ele imprime depois de `sign in`. O que ele leu some quando o contêiner para.

## Como remover

```sh
rm ~/.local/bin/mitoshi
rm -rf ~/.local/state/mitoshi ~/.config/mitoshi
```

A primeira linha remove o programa, a segunda o que ele leu e o que você configurou nele. Não sobra nenhum serviço rodando nem nada nos seus repositórios. O que você criou para ele em outros lugares se remove lá: um token ou um App no GitHub, em Settings, Developer settings, e a entrada no seu agente de código, por exemplo com `claude mcp remove mitoshi`.
