# Avisos

<!-- description: Escreva as regras que transformam uma execução em um achado, escolha para onde os avisos vão e veja o que disparou e o que foi enviado. -->

Os avisos respondem a duas perguntas: o que transforma uma execução em um achado, e para onde os achados são enviados. Abra a página na barra lateral (`/alerting`). As regras e os destinos (`sinks` no arquivo de configuração) são escritos, mudados e removidos ali, por quem pode mudar as configurações do servidor; todas as outras pessoas só leem. Uma mudança é salva no `mitoshi.yaml` (no banco de configurações, em um servidor do time que usa um) e vale na hora, também para as execuções que já estão lá. Você também pode editar o arquivo: o servidor o acompanha enquanto roda.

São três abas.

## Regras

A lista tem tudo o que pode gerar um achado: primeiro as suas regras, depois as das [extensões](31-extensions.md) e dos programas externos, e então cada detector embutido, pelo que ele olha: Duration, Split work, Cache, Resources, Failures e Operations. Cada um tem um botão de ligar e diz quantas das últimas 30 execuções concluídas ele marca. Um detector embutido que espera por dados diz isso (os de recursos precisam do [sampler](04-sampler-action.md)). O que você clica se abre ao lado da lista e tem um endereço próprio, como `/alerting/rules?open=PAR001`.

**New rule** (nova regra) fica no fim das abas e abre um formulário vazio. Uma regra marca um job, ou uma etapa, quando tudo o que você preenche é verdade: o nome, como terminou, quanto tempo levou, a parte no job, quanto tempo esperou, a CPU e a memória. Enquanto você escreve, o formulário mostra quais das últimas execuções ela marcaria, antes de você salvar. A mesma regra no arquivo:

```yaml
rules:
  - id: SLOW-LINT
    title: "Lint step is slow"
    when: { step_name: "lint", pct_of_job: ">40" }
    severity: medium
    action: "Run lint only on changed files"
```

Os números de um detector embutido são mudados no mesmo lugar, ao lado da lista e com a mesma prévia; [Settings](23-settings.md), Detection, mostra os de todos os detectores juntos. Para ser avisado de esperas longas por uma máquina, ajuste o detector `QUE001`. Ele olha uma execução por vez e, dentro dela, os jobs que mais esperaram por cada tipo de máquina: os 5% mais lentos. As esperas que só somam em muitas execuções pequenas aparecem em [Performance, Queue](03-the-portal.md#queue), e não como achado. Os detectores estão descritos em [detectores e diagnóstico](09-detectors-and-diagnosis.md).

## Destinos

Os lugares que ficam sabendo de uma execução: **Slack**, **Microsoft Teams**, **Webhook** (JSON assinado), **Generic JSON** (sem assinatura), as ferramentas de incidentes e os das extensões. A lista diz quando cada um envia e o que aconteceu com a última mensagem. Um destino se abre ao lado da lista, com o servidor para onde envia; o endereço completo nunca é mostrado. **Send a test message** envia uma mensagem de teste ao endereço salvo e diz o que voltou.

**New destination** (novo destino) fica no fim das abas e pede o tipo, o endereço e os eventos. Em um servidor local você pode colar o endereço: ele fica em um arquivo próprio que só você pode ler, ao lado da configuração, e nunca é escrito no `mitoshi.yaml`. Em um servidor do time você indica uma variável que começa com `MITOSHI_SINK_`, definida por quem opera o servidor.

### Ligar o Slack

1. No Slack, crie um **incoming webhook** (um endereço que recebe mensagens) no canal que deve saber das suas execuções. O Slack mostra o endereço.
2. No Mitoshi, abra Alerting, Destinations e aperte **New destination**. Escolha Slack e cole o endereço. Em um servidor do time, escolha a variável que guarda o endereço.
3. Escolha do que você quer saber, por exemplo de cada execução que falha, e salve.
4. Aperte **Send a test message**. A página diz o que o Slack respondeu, e a mensagem aparece no canal.

O Microsoft Teams funciona do mesmo jeito, com o endereço de um [webhook próprio](../CONFIG.md#microsoft-teams).

### No arquivo

```yaml
sinks:
  - { type: slack, url_env: SLACK_WEBHOOK_URL, on: [failure, "finding:high"] }
```

`on` aceita `failure`, `regression`, `finding:<severity>`, `broken_test` e `flaky_rate:<0-99>`. A URL tem de ser `https` e é lida da variável indicada em `url_env`. `repos` limita um destino a alguns repositórios (`owner/name` ou `owner/*`); sem isso, ele recebe as execuções de todos os repositórios que o servidor segue. Cada evento é enviado uma vez por destino e tentativa de execução, quando a execução termina, esteja ela aberta por alguém ou não; um `mitoshi serve` local lê quando alguém pede, se você não muda nada, e avisa sobre as execuções que você abre, a não ser que rode com `--sync background`. Para saber de uma execução só, em qualquer um dos modos, [siga essa execução](03-the-portal.md#follow-a-run) e escolha o destino ali. As ferramentas de incidentes (`incident_io`, `pagerduty`, `opsgenie`), as métricas do Prometheus e o OTLP são configurados como em [exportar](../EXPORT.md). O formato do corpo e as novas tentativas de envio estão em [CONFIG.md](../CONFIG.md#sinks).

Uma execução que terminou enquanto o servidor estava desligado não gera `failure`, `regression` nem `finding`. Os testes dela ainda são lidos quando ela terminou nas últimas 6 horas, então ela pode gerar os dois eventos abaixo. Uma execução que terminou antes disso não gera nada.

O `mitoshi analyze` avisa os destinos quando roda em um job do GitHub Actions, a não ser que você acrescente `--notify=false`. Digitado à mão ele não avisa ninguém, a não ser que você acrescente `--notify`.

### Testes que quebraram

Dois eventos olham os [testes](27-end-to-end-tests.md) da branch padrão, em todos os workflows dela juntos:

- `broken_test`: um teste quebrou, que é a palavra **Broken** das páginas de testes: as duas últimas execuções dele falharam, depois de uma que passou. Você recebe uma mensagem quando isso passa a ser verdade, e nenhuma pelas execuções que falham depois.
- `flaky_rate:20`: mais de 20% das 50 execuções mais novas tiveram um teste instável. Use qualquer número de 0 a 99.

```yaml
sinks:
  - { type: teams, url_env: MITOSHI_TEAMS_URL, on: [broken_test, "flaky_rate:20"] }
```

Uma execução envia uma mensagem por evento, com até dez testes e um link para cada um quando o servidor tem um endereço público. A mensagem espera pelos resultados da execução, e um reinício não a envia de novo. Um teste em [quarentena](14-concepts.md#flaky-tests-and-quarantine) fica de fora. As regras exatas estão em [CONFIG.md](../CONFIG.md#browser-tests), e também os passos para criar um webhook no [Microsoft Teams](../CONFIG.md#microsoft-teams).

## Há pouco

**Rules that fired** lista as regras e os detectores que marcaram uma das últimas 30 execuções concluídas, com um sinal para cada execução e a mais nova à direita. **Messages sent** lista as últimas mensagens, com a resposta de quem as recebeu, ou por que uma falhou ou foi descartada. Cada processo guarda as últimas 200 desde que iniciou.

## De onde o arquivo é lido

O `serve` e o `watch` leem o `mitoshi.yaml` da pasta em que rodam ou do caminho em `--config`. Um servidor do time lê o arquivo indicado em `actions_config`. Sem um arquivo, a primeira vez que você salva cria um. Um arquivo com uma chave desconhecida impede o início e lista todos os problemas. Enquanto o servidor roda, uma mudança salva no arquivo vale cerca de dois segundos depois; um arquivo com um erro não muda nada, e Settings diz a linha.
