# Integrações

<!-- description: Tudo o que o Mitoshi lê e para onde ele envia: execuções, testes, login, avisos, métricas e agentes, cada um com a página que o configura. -->

Todas as ferramentas que o Mitoshi lê ou para onde ele envia, por grupo, com a página que configura cada uma. Só o GitHub Actions é necessário. O resto fica desligado até você ligar na sua própria configuração.

Os nomes abaixo pertencem aos seus donos. O Mitoshi é um projeto independente: um nome diz de onde vêm os dados ou para onde vão, e não que o dono dele endossa o Mitoshi.

A maior parte dos logos do nosso site vem do [Simple Icons](https://simpleicons.org) (CC0 1.0). O do OpenTelemetry é dos OpenTelemetry Authors (CC BY 4.0), e o do Playwright vem do pacote dele (Apache-2.0). Microsoft Teams, Microsoft Entra ID e VS Code têm um ícone simples de propósito, porque a Microsoft não permite os logos dela sem uma licença.

## Execuções

| Ferramenta | O que faz |
| --- | --- |
| [GitHub Actions](22-data-sources.md) | Execuções, jobs, etapas e logs, lidos com o seu token ou com um GitHub App só de leitura |
| [GitHub Enterprise Server](19-enterprise.md#deployment) | O mesmo, a partir do endereço da API do seu próprio servidor |
| [Webhooks do GitHub](22-data-sources.md#webhook-first-polling-as-the-fallback) | Cada mudança de uma execução na hora em que acontece, com as consultas como reserva |
| [Action do sampler](04-sampler-action.md) | CPU, memória, disco e processos de um job, etapa por etapa |
| [Execuções locais](05-local-runs.md) | Comandos e jobs de workflow que você roda na sua própria máquina |
| [vtc](26-vtc.md) | Planos de teste, resultados de cache e tempos, e os tempos de volta para ele equilibrar os shards |

## Testes

Lidos dos artefatos que o seu workflow envia. Sem chave e sem serviço de gravação.

| Ferramenta | O que traz |
| --- | --- |
| [Playwright](27-end-to-end-tests.md#playwright) | Tentativas, etapas, capturas de tela, vídeos e traces |
| [Cypress](27-end-to-end-tests.md#cypress) | O estado de cada tentativa, capturas de tela e vídeos, e as etapas com o [nosso gravador](27-end-to-end-tests.md#record-the-steps-of-a-cypress-test) |
| [Go, pytest, Jest, Vitest, Node.js, Java, .NET, Rust, RSpec e outras](27-end-to-end-tests.md#every-other-stack) | O relatório que a ferramenta já escreve |
| [Qualquer coisa que escreva JUnit](27-end-to-end-tests.md#only-junit) | Resultados, tempos e mensagens |

## Login

Para o servidor do time. Vários podem estar ativos ao mesmo tempo. O Mitoshi na sua própria máquina não precisa de nenhum.

| Provedor | Configuração |
| --- | --- |
| GitHub | [OAuth app](../AUTH-PROVIDERS.md#github) |
| Okta | [OpenID Connect](../AUTH-PROVIDERS.md#okta), e contas por SCIM |
| Keycloak | [OpenID Connect](../AUTH-PROVIDERS.md#keycloak) |
| Microsoft Entra ID | [OpenID Connect](../AUTH-PROVIDERS.md#microsoft-entra-id), e contas por SCIM |
| Google Workspace | [OpenID Connect](../AUTH-PROVIDERS.md#google) |
| Auth0, PingOne, OneLogin, JumpCloud, authentik, ZITADEL, GitLab, Amazon Cognito, AD FS | [Uma seção para cada um](../AUTH-PROVIDERS.md) |
| Qualquer outro provedor | [OpenID Connect simples](../AUTH-PROVIDERS.md#any-other-provider) |

## Avisos

| Ferramenta | O que recebe |
| --- | --- |
| [Slack](21-alerting.md#destinations) | Falhas, pioras, achados e testes que quebraram |
| [Microsoft Teams](21-alerting.md#destinations) | Os mesmos eventos |
| [PagerDuty](../EXPORT.md#incident-tools) | Um incidente que se fecha sozinho quando o workflow volta a passar |
| [Opsgenie](../EXPORT.md#incident-tools) | O mesmo, como um alerta |
| [incident.io](../EXPORT.md#incident-tools) | O mesmo, como um evento de alerta |
| [Webhook](21-alerting.md#destinations) | JSON assinado, para qualquer coisa sua |

## Métricas e logs

| Ferramenta | O que recebe |
| --- | --- |
| [Prometheus](../EXPORT.md#prometheus) | As séries de cada repositório em `/metrics` |
| [OpenTelemetry](../EXPORT.md#otlp) | Cada execução como um trace, e as mesmas métricas, por OTLP |
| [Grafana](../EXPORT.md#grafana-dashboard) | Um quadro e regras de alerta para importar |
| [Syslog, HTTPS ou logs do OpenTelemetry](../GOVERNANCE.md#audit-stream) | O registro de auditoria, à medida que é escrito |

## Agentes

| Cliente | Configuração |
| --- | --- |
| [Claude Code, Claude Desktop, Cursor e VS Code](15-agents.md#register-the-server-in-a-client) | O servidor MCP só de leitura, na sua máquina ou por HTTP |
| [Qualquer outro cliente MCP](10-cli-tui-mcp.md#mcp) | O mesmo servidor, por stdio ou HTTP |

## Os seus

Uma pasta é uma [extensão](31-extensions.md): ela acrescenta detectores, leitores de testes, destinos de avisos, blocos, preços de runner ou links enquanto o Mitoshi roda.
