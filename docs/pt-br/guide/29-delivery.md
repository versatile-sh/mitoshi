# Entregas

<!-- description: Com que frequência você faz deploy, quanto tempo uma mudança leva para chegar a quem usa, quantos deploys dão errado e o que conta como um. -->

**Delivery** (`/delivery`, uma visão de **Performance**) responde a quatro perguntas: com que frequência você faz deploy, quanto tempo uma mudança leva para chegar a quem usa, com que frequência um deploy dá errado e quanto tempo leva para se recuperar. Ela cobre todos os repositórios seguidos até você escolher um e segue o intervalo de tempo da barra do topo.

Cada número abre a lista de onde foi contado, e a página diz o que ela considera um deploy. Um número sem uma fonte diz "n/a", nunca 0.

| Número | Como é contado |
|---|---|
| **Deploys** | Os deploys que terminaram bem, como um ritmo: por dia, por semana ou por mês. Um que depois foi desfeito ou revertido continua sendo um deploy |
| **Lead time for changes** (tempo até entregar) | Do primeiro commit de um pull request até o fim do primeiro deploy bom que o levou. O de costume |
| **Change failure rate** (taxa de falha) | Os deploys que falharam, entre todos os que terminaram |
| **Time to restore** (tempo para recuperar) | Do fim de um deploy que falhou até o fim do próximo bom. O de costume; "not yet" enquanto nenhum bom veio depois |

## O que conta como um deploy

Um deploy é uma de três coisas:

| Definição | Um deploy é |
|---|---|
| Um environment do GitHub | Um deployment para esse environment que terminou |
| Um workflow | Uma execução desse workflow que deu certo ou falhou. As execuções de um pull request ficam de fora |
| Uma branch | Um push para essa branch: as execuções dele juntas, com falha quando uma delas falhou |

Um repositório com deployments no GitHub não precisa de nada de você: a página usa o environment mais usado, e um que parece produção vem antes dos outros. Um repositório sem eles não tem números até alguém dizer o que é um deploy ali. Escolha o repositório e depois escolha na lista: workflows com um nome como "deploy", "release" ou "publish" vêm primeiro.

A sua escolha fica no seu navegador e faz parte do endereço, então um link copiado mostra os mesmos números a outra pessoa. Para que ela seja a definição de todos, copie o YAML da página para a [configuração](../CONFIG.md#delivery), que o servidor acompanha sem reiniciar:

```yaml
delivery:
  acme/shop: "environment:production"
  acme/api: "workflow:Deploy"
  acme/docs: "branch:main"
```

A ordem é: o endereço, depois a sua própria escolha, depois a configuração, depois o environment mais usado.

## O que conta como falha

| Resultado | Significado |
|---|---|
| **Succeeded** (deu certo) | Terminou bem, e nada do que levou foi desfeito |
| **Failed** (falhou) | O próprio deploy terminou com um erro |
| **Rolled back** (voltou atrás) | Terminou bem, e depois um commit mais antigo foi para produção de novo |
| **Reverted** (revertido) | Terminou bem, e depois um pull request que ele levou foi revertido: um pull request com merge feito e o título que o GitHub escreve, `Revert "…"` |

Um problema corrigido com um commit novo, sem uma reversão, não deixa rastro no GitHub e não é contado. Leia a taxa como "pelo menos".

## O que é uma mudança

Uma mudança é um pull request com merge feito na branch padrão. O relógio começa no primeiro commit dele, ou quando ele foi aberto, se isso foi antes. Ele para no fim do primeiro deploy bom daquele commit, ou de qualquer um depois. Um commit enviado sem pull request não tem esse tempo, e uma mudança que ainda espera pelo deploy dela não está na lista.

## Os blocos

- **Deploys by day** mostra os deploys bons e os que falharam. Um intervalo acima de 45 dias aparece por semana.
- **Lead time by day** é o de costume das mudanças entregues em cada dia, o do meio. Um dia sem nenhuma não tem barra.
- **Counted from** é a lista por trás dos números. **Repositories** os põe lado a lado e diz o que é um deploy para cada um; escolha ali outra definição. **Deploys**, **Changes** e **Failures** são os 200 mais novos de cada, e uma linha abre a execução ou o pull request.
- **What counts as a deploy** fica no lugar deles enquanto nada é medido: escolha o workflow, o environment ou a branch que entrega cada repositório. O seu navegador guarda a escolha; **Only you see this** (só você vê isto) tem as linhas da configuração que fazem dela a escolha de todos.

O texto pequeno abaixo de um número compara com o período anterior de mesma duração, quando esse período foi lido inteiro.

## O que é lido do GitHub

Os deployments com os estados deles, os pull requests com merge feito no intervalo e no período anterior, e a lista de execuções. Eles são lidos quando você abre a página e guardados por 10 minutos, dentro do orçamento de requisições do servidor. A página responde depois de dois segundos com o que tem e se completa sozinha.

O token precisa poder ler deployments e pull requests. Quando ele não pode ler os deployments de um repositório, a página diz isso, e ainda dá para indicar um workflow ou uma branch.

## CSV, API e agentes

**CSV** baixa os números de todos os repositórios, ou os deploys ou as mudanças do que você escolheu; ele precisa da ação `export`. `GET /api/delivery` dá a mesma resposta, com `deploy=kind:NAME` para a definição: veja [CONTRACT.md](../../CONTRACT.md#http-api). Os agentes a leem com `get_delivery`: veja [agentes](15-agents.md).

Os títulos, as branches e os nomes são texto dos seus repositórios e aparecem como tal.
