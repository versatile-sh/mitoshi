# Extensões

<!-- description: Uma pasta que acrescenta detectores, leitores de testes, destinos de avisos, blocos, preços ou links enquanto o servidor roda, sem reiniciar. -->

Uma extensão é uma pasta com um arquivo `extension.yaml`. Ela acrescenta algo ao Mitoshi sem mudar o código dele e sem reiniciar: ponha a pasta no diretório de extensões e ela funciona alguns segundos depois; mude a pasta e a versão nova assume; tire a pasta e não sobra nada dela.

Abra **Settings**, Connections, **Extensions** (`/settings/extensions`) para ver o que está instalado. Cada extensão é uma linha com um botão de ligar e o que ela acrescenta; um clique a abre, com o que ela fez desde que o servidor iniciou, o hash dos arquivos dela e, em uma que não carrega, o que está errado e onde.

## O que uma extensão pode acrescentar

| Tipo | O que acrescenta | Como dados ou como programa |
|---|---|---|
| `rules` | Um detector: um achado para um job ou uma etapa pelo nome, pelo resultado ou pelo tempo e pela memória que usa | Dados |
| `detectors` | Um detector que uma condição não consegue descrever | Um programa que lê a execução e escreve achados |
| `readers` | Resultados de testes do relatório de uma ferramenta que o Mitoshi não conhece | Um mapeamento a partir de JSON, NDJSON ou XML, ou um programa |
| `sinks` | Uma mensagem para um chat, um sistema de chamados ou um endereço seu | Um modelo do corpo, com um endereço vindo de uma variável ou de um arquivo de segredo |
| `panels` | Um gráfico na Home, em um repositório ou em uma execução | Um título, uma consulta e uma forma |
| `prices` | Quanto custa um minuto dos seus próprios runners | Dados |
| `links` | Um link de um repositório, uma execução, um job, um teste ou um pull request para outra ferramenta | Um endereço com lugares como `{run_id}`. O link não aparece enquanto um lugar não tem valor, como `{completed_ms}` de uma execução que não terminou |

Prefira dados. Um programa é para o que os dados não conseguem dizer, e um servidor do time não roda nenhum até quem o opera permitir.

## A primeira

```sh
mkdir -p ~/.config/mitoshi/extensions && cd ~/.config/mitoshi
mitoshi extension new detector slow-install --dir extensions
mitoshi extension check extensions/slow-install
```

`new` escreve uma pasta que já funciona como está; acrescente `--program` a um detector ou a um leitor de testes para começar por um programa. `check` diz o que está errado e onde, e roda a extensão em uma execução inventada ou nas `samples` dela, sem enviar nada. `mitoshi extension list` imprime o que está no diretório.

Uma regra inteira:

```yaml
schema: mitoshi.extension/1
name: slow-install
version: 0.1.0
description: Says which steps install packages for too long.
rules:
  - id: INSTALL001
    title: Installing the packages takes too long
    severity: medium
    when:
      step_name: "(?i)install"
      duration_s: ">120"
    action: Keep the packages in a cache between the runs.
```

Os achados dela trazem o nome da extensão: `slow-install:INSTALL001`. As chaves de cada tipo estão em [`extension.schema.json`](../../extension.schema.json), que um editor pode conferir enquanto você digita.

## Cinco para copiar

[`examples/extensions`](../../../examples/extensions) tem uma regra, um programa detector, um leitor para o Robot Framework, um destino para o Google Chat e links para um sistema de logs. Um teste põe cada uma em um servidor que está rodando, muda, quebra e remove.

## Quando algo está errado

| O que você vê | O que quer dizer |
|---|---|
| Nenhuma palavra, só o que ela acrescenta | Esta versão está valendo |
| **Broken** (quebrada) | Esta versão tem um erro, com o arquivo e a linha. A última versão certa continua valendo |
| **Refused** (recusada) | Quem opera o servidor não permite: ela roda um programa e `programs` é `false`, ou o hash dela não é o fixado |
| **Off** (desligada) | Alguém a desligou aqui. Ela continua desligada, mesmo quando a pasta é trocada |

O servidor olha a pasta a cada poucos segundos. **Read it now** olha na hora.

## Um leitor de testes

Um mapeamento diz onde os testes estão no relatório e quais palavras querem dizer passou e falhou. Este lê o `output.xml` do Robot Framework:

```yaml
readers:
  - id: output
    files: ["output.xml"]
    artifacts: ["robot*"]
    format: xml
    tests: "**.test"
    fields: { name: "@name", suite: ^.@name, duration_s: status.@elapsed, message: status }
    status: { from: status.@status, passed: PASS, failed: FAIL, skipped: SKIP }
```

Um caminho desce por nomes ligados por pontos. `@name` é um atributo do XML, `*` é um nome qualquer, `**` qualquer profundidade, e `^` sobe um nível. Os resultados aparecem na aba **Tests** da execução, com o nome da extensão e a mensagem de cada falha, e nas páginas sobre testes.

Uma execução lida antes de a extensão chegar, ou antes de ela mudar, é lida de novo quando você a abre. Até lá, as listas mostram o que foi lido na primeira vez. Uma execução cujos artefatos expiraram mantém os resultados que tem.

## Um destino de avisos

O corpo é um modelo sobre o evento: `{{.run.repo}}`, `{{.run.workflow}}`, `{{.run.conclusion}}`, `{{range first 5 .findings}}`. Cada valor é protegido conforme o lugar em que fica, e `plain` tira de um texto que veio de uma execução os sinais de formatação do chat. O endereço vem de uma variável cujo nome começa com `MITOSHI_EXT_`, ou de um arquivo no diretório de segredos; ele nunca é escrito no manifesto (o arquivo `extension.yaml`) nem mostrado por inteiro.

Um servidor local que só lê o GitHub quando alguém pede não percebe uma execução que termina, então os destinos dele ficam em silêncio, a não ser para uma execução que você [segue](03-the-portal.md#follow-a-run). Inicie com `mitoshi serve --sync background` para saber de todas. Uma mensagem de teste, na página [Alerting](21-alerting.md), funciona nos dois modos.

## Em um servidor do time

- Quem pode escrever no diretório pode acrescentar uma extensão, então dê esse direito às pessoas que podem configurar o servidor. Não há como enviar uma pela página.
- Os programas ficam desligados até `extensions.programs: true`. Eles rodam sem shell e com um ambiente vazio, com um limite de tempo, de saída e de quantos rodam ao mesmo tempo; os direitos são os do usuário que roda o servidor.
- `pins` e `pinned_only` só aceitam o conteúdo que você revisou.
- Cada carga, mudança, remoção, recusa e troca de estado fica no registro de auditoria, com o hash.

As chaves e os limites estão em [CONFIG.md](../CONFIG.md#extensions), e o que uma extensão pode e não pode fazer no [modelo de segurança](../SECURITY-MODEL.md#extensions).
