# Custo de CI

<!-- description: Os minutos cobrados e o dinheiro por dia, repositório, workflow e runner, o orçamento do mês com previsão e o que foi pago por nada. -->

**Cost** (`/cost`, uma visão de **Performance**) transforma as execuções concluídas do intervalo escolhido em minutos cobrados e em dinheiro: por dia, por repositório, workflow e classe de runner, no mês em relação ao orçamento dele, e por pull request com merge feito. Ela também diz que parte do dinheiro não serviu para nada. Para saber qual mudança fazer primeiro, abra [o que mudar](28-tuning.md).

A página segue o intervalo de tempo e a organização da barra do topo. Ela cobre todos os repositórios que você pode ler e nunca abre um por conta própria. Os filtros **Repository**, **Workflow** e **Branch type** reduzem a página inteira, com o mês e o CSV, a um valor de cada. São os filtros de todas as páginas, então o que você escolheu em Runs continua escolhido aqui.

## O que é contado

Para cada job iniciado de uma execução concluída:

| Número | Como é feito |
|---|---|
| **Minutos** | A duração do job, arredondada para cima até o minuto inteiro, com um no mínimo. Um job pulado e um job que nunca começou não contam |
| **Minutos cobrados** | Os minutos vezes o multiplicador da classe de runner do job na tabela de preços. Os minutos de runners próprios não têm multiplicador |
| **Custo** | Os minutos vezes a taxa da classe, em dólares por minuto |

A classe de runner é a que está em [CONTRACT.md](../../CONTRACT.md#http-api): a família do sistema operacional (`linux`, `windows`, `macos`), com `-arm`, `-large`, `-xl` ou `-N-cores` para os outros runners do GitHub, e `self-hosted` para os próprios.

**Os runners próprios** custam a taxa de runner próprio da tabela de preços, 0 no início. Eles são a classe `self-hosted` em **Runners**, então os minutos deles continuam visíveis quando não custam nada. `GET /api/cost` e `get_cost` os mantêm separados dos runners do GitHub.

O dinheiro é um número inteiro de microdólares, somado de forma exata; ele só é arredondado quando um valor é desenhado na tela. A página, o CSV e a API concordam até o último microdólar.

## Os blocos

| Bloco | Mostra |
|---|---|
| **This month** | Quanto as execuções do mês custaram até agora, e a parte do orçamento já usada |
| **Cost in the range** | As execuções, os minutos cobrados e o dinheiro do intervalo escolhido |
| **Per merged pull request** | O custo no intervalo dividido pelos pull requests com merge feito nele. As execuções de todas as branches contam, a não ser que um tipo de branch esteja escolhido |
| **Money lost** | O que não serviu para nada, em dinheiro e como parte do total |
| **Over time**, By day | Uma barra para cada dia UTC, empilhada pelo que a tabela abaixo lista. Acima de cinco nomes, os menores são desenhados juntos; a tabela tem todos |
| **Over time**, This month | O total que vai se somando, o que se espera até o fim do mês e o orçamento como uma linha |
| **Where money is lost** | O arredondamento, os jobs que rodaram de novo e as execuções canceladas |
| **Where the money goes** | Uma lista por vez, os mais caros primeiro: **Repositories**, **Workflows**, **Runners** com os minutos cobrados e a parte deles, **Jobs**, em que um job que roda em várias máquinas conta como um, e **Budgets** com o que foi gasto, o que se espera e se o mês fica dentro. Um job abre [o que mudar](28-tuning.md) para o workflow dele. Uma lista que não tem nada para comparar com os filtros escolhidos não aparece: com um repositório só, a página começa pelos workflows dele |

**Money lost** (dinheiro perdido) tem três partes, e um job conta em uma só:

- **Jobs que rodaram de novo**: os jobs que uma tentativa posterior de uma execução refez.
- **Execuções canceladas**: os jobs que já tinham começado quando a execução deles foi cancelada.
- **Arredondamento para cima**: o GitHub cobra cada job até o minuto cheio. Esta é a parte do último minuto que um job em um runner do GitHub não usou, então jobs em menor número e mais longos perdem menos.

**CSV** baixa os totais, as três tabelas e os dias do intervalo. As células que começam com `=`, `+`, `-` ou `@` recebem um apóstrofo na frente, para que uma planilha não as rode como fórmula. O CSV precisa da ação `export`, além de `read_runs`.

## Quanto é contado

Toda execução concluída do intervalo conta: o GitHub lista até 1000 execuções por pergunta, de até 100 repositórios. Uma execução que foi iniciada de novo conta com todas as tentativas: um job que rodou duas vezes conta duas vezes, porque o GitHub cobra cada uma, e um job que não rodou de novo conta uma vez. Os jobs de cada execução custam uma requisição, então são lidos para as 20 execuções mais novas de cada workflow, 150 ao todo. Uma execução cujos jobs não foram lidos conta como uma execução média do workflow dela. Uma linha abaixo da tabela diz quantas foram lidas e se falta alguma coisa.

## O orçamento do mês

Um orçamento é um valor em dólares para um mês do calendário em UTC: um para tudo junto, e um para cada repositório que precisa do seu. Um administrador o define em **Where the money goes**, **Budgets**, ou na [configuração](../CONFIG.md#monthly-budget):

```yaml
cost:
  budget:
    monthly_usd: 400
    repos:
      acme/shop: 120
```

O que é salvo na página vale mais que o arquivo. Nada para quando um orçamento é atingido: ele é um número para olhar. Um orçamento vale para todas as execuções juntas, então, enquanto um workflow ou um tipo de branch está escolhido, a página mostra a previsão sem ele.

**A previsão** soma ao que foi gasto o que ainda se espera. Ela aprende com os dias inteiros antes de hoje, até 28 deles, com dias úteis e fins de semana separados, e precisa de pelo menos 5 dias. Ela é uma faixa: quatro meses em cada cinco terminam dentro dela, se os dias seguintes forem como os anteriores. A página diz a confiança:

| Confiança | A faixa vai |
|---|---|
| Alta | No máximo 10% para cima ou para baixo |
| Média | No máximo 25% para cima ou para baixo |
| Baixa | Além disso |

| Estado | Significado |
|---|---|
| **Within budget** (dentro) | A faixa inteira está abaixo do orçamento |
| **May go over** (pode passar) | O orçamento está dentro da faixa |
| **Going over** (vai passar) | A faixa inteira está acima do orçamento. A página diz em que dia o orçamento acaba |
| **Over budget** (passou) | Ele já foi gasto |

## A tabela de preços

Os administradores editam a tabela em **Settings, CI prices**. Cada classe de runner tem um **multiplicador** e uma taxa em **dólares por minuto**, e a taxa de runner próprio é um campo separado.

Os valores do início são os preços de tabela dos runners do GitHub, tirados em 2026-12-18 de <https://docs.github.com/en/billing/reference/actions-runner-pricing>, sem os descontos de repositórios públicos:

| Classe | Multiplicador | Dólares por minuto |
|---|---|---|
| `linux` (2 núcleos) | 1 | 0.006 |
| `windows` (2 núcleos) | 2 | 0.010 |
| `macos` | 10 | 0.062 |
| `linux-arm` | 1 | 0.005 |
| Runners maiores (`linux-8-cores`, `windows-16-cores`, `macos-large`, `macos-xl` e assim por diante) | 1 | O preço de tabela de cada um, como em [CONFIG.md](../CONFIG.md#list-prices) |

Os runners maiores são cobrados por minuto, na taxa do tamanho deles, e não usam os minutos incluídos no plano, então o multiplicador deles começa em 1. Mude qualquer número para combinar com o seu plano. A página mostra a data em que os preços de tabela foram tirados, e **Use the list prices** os carrega no formulário.

Salvar cria uma **versão**: o pedido diz a versão que a pessoa viu, e duas pessoas editando não apagam a mudança uma da outra (a segunda recebe um conflito e recarrega). Cada vez que alguém salva, o registro de auditoria guarda os hashes da tabela antes e depois. Com `platform.settings: database`, as versões ficam no Postgres e todas as réplicas leem a mesma tabela; sem isso, a tabela fica na memória e volta aos preços de tabela quando o servidor reinicia, e a página diz isso.

O `cost.prices` do `mitoshi.yaml` é separado: ele dá preço à lista de execuções, à visão geral e às estimativas dos detectores, e é lido no início. Os preços novos valem também para as execuções que já estão na lista. A tabela desta página dá preço à página de custo de CI, a [o que mudar](28-tuning.md), aos arquivos CSV e às ferramentas MCP delas.

## API e MCP

`GET /api/cost/window` responde pelo intervalo, `GET /api/cost/month` pelo mês, com a previsão e o orçamento, e `GET /api/settings/cost` traz a tabela de preços: veja [CONTRACT.md](../../CONTRACT.md#http-api). `GET /api/cost` é o relatório mais curto das execuções mais novas, até 25 por repositório e 150 ao todo, que a Home mostra e os agentes leem com `get_cost`: veja [agentes](15-agents.md). Ele lê menos execuções que a página, então os totais dele podem ser menores.
