# Começar (na sua máquina)

<!-- description: Compile o programa, informe um token e acompanhe as execuções do seu repositório em 127.0.0.1:7788 em poucos minutos. -->

Veja as execuções do seu repositório em `127.0.0.1:7788` em poucos minutos.

São três passos: compilar, entrar no GitHub e iniciar.

## 1. Compile

Ainda não há versão publicada, e só uma versão publicada traz o painel pronto para usar. Compile a partir do código, com Go 1.27 e pnpm:

```sh
git clone https://github.com/versatile-sh/mitoshi
cd mitoshi
(cd web && pnpm install --frozen-lockfile && pnpm build)
go build ./cmd/mitoshi
```

O passo `pnpm build` gera o painel que vai dentro do `mitoshi serve`. Sem esse passo, o binário ainda roda `analyze`, `run`, `tui` e `mcp`, e o `serve` responde pela API, com uma única página que repete estas instruções no lugar do painel. O instalador de uma linha, `curl -fsSL mitoshi.versatile.sh/install | sh`, faz por você só o último passo. Por isso, até a primeira versão, ele também deixa o painel de fora ([Versões](../../guide/16-releases.md)).

## 2. Informe um token

O token é lido de `MITOSHI_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN` e depois de `gh auth token`, nessa ordem. Ele fica dentro do processo e nunca chega ao navegador.

```sh
gh auth login          # uma vez, se você usa a CLI do GitHub
export GH_TOKEN=...    # ou qualquer uma das variáveis acima
```

Basta um token, fine-grained ou clássico, que possa ler Actions e pull requests do repositório.

Para não dividir mais a cota do seu token pessoal, rode `mitoshi app create` uma vez: ele abre o GitHub, você aprova uma App que só lê, e a chave fica guardada nesta máquina com modo 0600 e nunca é impressa. Instale a App nas suas organizações; o `serve` passa a usar o token de instalação dela para essas organizações e o seu token do `gh` para o resto. Os detalhes estão em [Deploying mitoshi](../../DEPLOY.md#own-github-app-for-a-local-serve).

## 3. Inicie

```sh
./mitoshi serve --open
```

Ele abre o navegador e diz o que faz:

```text
mitoshi listening on http://127.0.0.1:7788
  repositories  all that octocat can see, at most 100
  github        octocat, with the token of the gh CLI
  to stop       Ctrl+C
```

O servidor só escuta nesta máquina. Para seguir poucos repositórios, diga quais: `./mitoshi serve --open --discover=false --repo owner/name --repo owner/other`.

### Quais repositórios aparecem

Com um token do GitHub, o `serve` segue todos os repositórios que o token consegue ver (os seus, aqueles em que você colabora e os das organizações de que você participa), além dos que você fixar com `--repo`. Repositórios arquivados ou desativados ficam de fora. Se você perde o acesso a um repositório, ele sai da lista em cerca de cinco minutos.

| Opção | Efeito |
|---|---|
| `--discover=false` | Segue só `--repo` (e as execuções locais) |
| `--org acme` | Procura só repositórios da `acme`; pode ser repetida. Fixa o escopo das organizações: Settings, Organizations passa a mostrá-lo só para leitura |
| `--max-repos 100` | Limite de repositórios encontrados, os de push mais recente primeiro. Os fixados com `--repo` nunca contam nem são cortados. Um aviso no log diz quando o limite corta a lista |
| `--api-budget 3000` | Requisições REST por hora que os repositórios encontrados podem usar |

A busca lista `GET /user/repos?affiliation=owner,collaborator,organization_member&sort=pushed&per_page=100` (em páginas; a resposta fica em cache por 5 minutos e é conferida a cada minuto). O GitHub não diz nessa lista se o Actions está ativo, então um repositório sem Actions simplesmente não mostra execuções.

Para escolher as organizações no próprio painel, abra Settings, Organizations: a página lista cada dono que o seu token vê, com o número de repositórios, e você marca os que quer mostrar (ou escolhe "Show all"). A escolha fica guardada no diretório de estado (`org-scope.json`), vale na hora para a barra lateral, para as páginas da frota e para as consultas, e as organizações que você não marcou deixam de ser consultadas. A ordem de prioridade: `--org` (ou `discover.orgs` na configuração de um time) vence, e a seção fica só para leitura com esse motivo; depois vem a escolha guardada; por fim, todos os donos. Com mais de um dono e nenhuma escolha ainda, a Home mostra uma única vez um convite com o link para a seção. Os repositórios que você segue à mão, com `--repo` ou com a lista Followed repositories, nunca são escondidos pelo escopo.

**Um `serve` local guarda o que já leu e nunca consulta o GitHub em segundo plano.** Uma página que já foi lida aparece na hora, a partir do que está guardado, mesmo depois de reiniciar. Enquanto você olha para ela, o servidor pergunta ao GitHub se algo mudou: uma resposta sem mudança é um `304`, que não custa nada, e uma mudança é lida sozinha e colocada no lugar dela na página aberta. O que não pode mais mudar, como os jobs, as etapas e os logs de uma tentativa terminada, nunca é pedido de novo. Uma página só espera pelo GitHub na primeira vez e quando você aperta o botão de atualizar da barra do topo, que pergunta sobre o que está na tela e nada mais; apertar de novo em poucos segundos responde com o que está guardado. Você também pode escolher um intervalo de atualização automática (ela começa desligada). A barra do topo diz quando as execuções foram conferidas pela última vez ("Synced 12m ago"). A página de uma execução em andamento lê essa execução de novo a cada 15 segundos enquanto está na tela. Para fechar a página e mesmo assim saber como a execução terminou, [siga a execução](../../guide/03-the-portal.md#follow-a-run). A busca de repositórios (`--discover`) roda uma vez no início e de novo quando você atualiza a lista de repositórios. Para ter o comportamento antigo, guiado por um temporizador, inicie com `--sync=background` (ou defina `polling.sync: background` no arquivo de configuração); o servidor do time não muda e continua com webhooks e uma consulta periódica de conferência.

Com `--sync=background`, o custo das consultas tem limite. Cada repositório encontrado tem suas próprias consultas, com o intervalo rápido (execuções em andamento) e o lento (parado) de sempre, requisições com ETag e passagem para ativo quando chega um webhook. O orçamento estica os intervalos para que `n` repositórios encontrados façam no máximo `--api-budget` requisições por hora: os parados esperam `n x 3600 / budget` segundos (cerca de 2 minutos para 100 repositórios a 3000 por hora), os que têm execução em andamento esperam um décimo disso (cerca de 12 segundos), nunca mais rápido que `--fast` e `--slow`. Os repositórios fixados mantêm os seus intervalos e não entram no orçamento. O servidor do time tem a mesma busca, para cada pessoa que entra; veja o [guia do servidor do time](../../guide/06-team-server.md#repository-discovery).

A sua cota do GitHub continua sua: as leituras do próprio Mitoshi (e, com `--sync=background`, as consultas dele) gastam no máximo 20% do limite por hora do token (`--github-budget`, ou `github.budget_percent` no arquivo de configuração), contando só as requisições que o Mitoshi fez, e não as das suas outras ferramentas. Conforme essa parte acaba, ele espaça as consultas em segundo plano e as pausa até a janela recomeçar, mostrando enquanto isso as execuções guardadas; as páginas que você abre são sempre lidas ao vivo, e só o limite do próprio GitHub as interrompe.

Para abrir uma execução direto:

```sh
./mitoshi watch https://github.com/owner/name/actions/runs/123
```

**A primeira abertura se completa sozinha.** A página diz quais repositórios está lendo ("Reading 3 of 12" na barra do topo), lista primeiro as execuções deles e depois lê os jobs por trás das esperas e dos custos. Um repositório que o GitHub recusa, por exemplo por um nome digitado errado, aparece no topo da página com o motivo.

**Siga outro repositório sem reiniciar** em Settings, General: digite `owner/name` e aperte Follow. Um servidor que não segue nada mostra o mesmo formulário no lugar das páginas.

## 4. Dê uma olhada

Abra `http://127.0.0.1:7788`. A Home lista os repositórios que você segue; abra **Runs** em um deles e depois uma execução. Aperte `?` para ver os atalhos do teclado. Veja [o painel](../../guide/03-the-portal.md).

## Guarde o histórico

Por padrão, o histórico fica em arquivos, em `file:$XDG_STATE_HOME/mitoshi/store` (`~/.local/state/mitoshi/store` quando `XDG_STATE_HOME` não está definida). Para usar outro lugar, ou para não guardar nada, passe `--store`:

```sh
./mitoshi serve --store file:$HOME/.local/share/mitoshi
./mitoshi serve --store memory
```

Com `memory`, tudo some ao sair. Só um processo por vez pode usar um diretório.

Ao lado do histórico ficam guardados até 256 MB do que o GitHub respondeu. O que ninguém usa há mais tempo sai primeiro e é pedido de novo quando você abre a página.

## GitHub Enterprise Server

```sh
./mitoshi serve --api-url https://ghes.example.org/api/v3
```

## Outras formas de ver

```sh
./mitoshi tui --repo owner/name       # painel no terminal
./mitoshi analyze <run-url> --format md
```

Algo deu errado? Veja a [solução de problemas](../../guide/13-troubleshooting.md).
