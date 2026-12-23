# Segurança e verificação

<!-- description: O que o Mitoshi faz com os seus dados, o que fica público, os documentos para uma análise de segurança e como relatar uma falha. -->

## O que o Mitoshi faz com os seus dados

- O token do GitHub fica no processo. Ele nunca chega ao navegador e nunca é escrito em um log nem guardado.
- O texto que vem do CI (nomes de etapas, títulos de commits, linhas de log) é tratado como texto em que não se confia. Ele tem um tamanho máximo, perde os caracteres de controle e é protegido onde quer que apareça. Os achados o mantêm separado do texto da ação sugerida.
- Nada roda em seu nome. As correções sugeridas são texto. Escrever no GitHub (um check para o sampler, um comentário em um pull request) é algo que você liga, recurso por recurso.
- O sampler lê contadores, nomes de processos e memória. Ele nunca grava os argumentos nem o ambiente de um processo.
- Os detectores externos e as regras do `mitoshi.yaml` rodam sem token e sem shell, e só a partir de um arquivo que você passa com `--config`.

## As páginas de um replay

Um [replay](27-end-to-end-tests.md#replay-a-test) mostra as páginas que um teste, talvez de um pull request vindo de um fork, tinha na tela. O Mitoshi nunca abre uma página dessas como ela é. Ele a escreve de novo só com o que pode ser visto, põe os estilos e as imagens dentro dela e a mostra em um frame que não roda nenhum script, não carrega nada, não envia nada e não vê nada do Mitoshi nem da sua sessão. As [ameaças e os testes delas](../SECURITY-MODEL.md#pages-of-a-replay) estão no modelo de segurança.

Um replay pode mostrar o que estava na tela, então ele precisa da mesma permissão que uma captura de tela. `tests.media: off` desliga os dois.

## O selo

O [selo](27-end-to-end-tests.md#a-badge-for-a-readme) de um repositório é o único resultado que o Mitoshi dá sem login. Ele fica desligado até quem opera o servidor [listar o repositório](../CONFIG.md#badges), e um repositório privado nessa lista mostra o resultado dele a todos que alcançam o servidor.

- Ele diz `passed`, `unknown` ou quantos testes falharam. Nenhum teste, erro, branch, workflow, commit ou data aparece na imagem nem nos cabeçalhos dela.
- Um repositório que não está na lista, um que não existe e um endereço sem sentido recebem o mesmo 404, antes de qualquer coisa ser lida.
- Uma branch ou um workflow que não está na lista responde `unknown`, exista ou não.
- Nada do pedido entra na imagem, que não tem script, estilo nem link.
- Um pedido nunca chama o GitHub, e um resultado fica guardado por um minuto, então muitos pedidos de um selo custam uma leitura só do armazenamento.
- As execuções de pull requests não contam. Um workflow que roda na branch padrão e testa ali o código de um pull request (`workflow_run`, `issue_comment`) conta: deixe-o de fora indicando outro workflow no endereço.

## O cartão de um link

O [cartão](03-the-portal.md#the-card-of-a-link) que um link mostra em um chat é público: um robô sem login o lê, e todos no chat o veem. Ele só diz o nome de uma execução, de um pull request ou de um repositório em um servidor em que ninguém precisa de login nem do [endereço de uso único](07-auth-and-access.md#sharing-a-local-server) para ler isso.

- Em qualquer outro lugar, e para o que não existe, a página e a imagem são as gerais, byte por byte, e nada é consultado para decidir isso.
- O robô de um chat nunca gasta um endereço de uso único que alguém mandou ali.
- Os títulos, as branches e os nomes de jobs vêm do GitHub. Eles são cortados, perdem os caracteres de controle e são protegidos antes de entrar na página, e a imagem é desenhada pelo próprio Mitoshi, com as fontes dele.
- Um cartão nunca chama o GitHub.
- `features: { cards: false }` desliga os cartões.

## Documentos

| Documento | Para |
|---|---|
| [SECURITY-MODEL.md](../SECURITY-MODEL.md) | O modelo de ameaças, a lista dos dados, por quanto tempo ficam e os controles |
| [SECURITY-HOMOLOGATION.md](../SECURITY-HOMOLOGATION.md) | Uma lista de conferência para times que o analisam antes de aprovar |
| [AUTHZ.md](../AUTHZ.md) | Quem pode ler qual repositório, e a análise de como alguém tentaria contornar isso |
| [VERIFY.md](../VERIFY.md) | Conferir uma versão: hashes, assinaturas, prova de origem e SBOMs |
| [DEPENDENCIES.md](../DEPENDENCIES.md) | A revisão das dependências diretas |
| [SECURITY.md](../../../SECURITY.md) | Relatar uma vulnerabilidade, e em quanto tempo vem a resposta |

## Conferir uma versão

Ainda não há uma versão publicada. As versões vão trazer seis arquivos, `checksums.txt`, atestados de origem, assinaturas do cosign e SBOMs. A ordem das checagens está em [VERIFY.md](../VERIFY.md); o principal é:

```sh
gh release download "v$VERSION" -R versatile-sh/mitoshi
gh attestation verify checksums.txt -R versatile-sh/mitoshi --signer-workflow versatile-sh/mitoshi/.github/workflows/release.yml
sha256sum --check --strict checksums.txt
```

Para uma aprovação, use os blocos completos do VERIFY.md, porque eles também fixam a referência e o hash do código.

## SBOM e VEX

Cada versão traz SBOMs, as listas de tudo o que entra nos programas em Go e na parte web. Quando se conhece uma vulnerabilidade em algo que ela traz, ela também vem com `mitoshi_$VERSION.openvex.json`, que diz se a versão é afetada e por quê ([docs/VERIFY.md](../VERIFY.md#vulnerability-statements)). `tools/release/sbom` e `tools/release/vex` escrevem os dois.

## Compile de novo

`tools/release/reproduce.sh "$VERSION" checksums.txt` compila a tag na sua máquina e compara cada hash com o da versão publicada ([docs/VERIFY.md](../VERIFY.md#rebuild-the-release-yourself)).

## Relatar uma vulnerabilidade

Use o relato privado de vulnerabilidades do GitHub, na aba Security do repositório. Não abra uma issue pública. Nunca inclua um token de verdade.
