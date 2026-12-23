# Mitoshi para empresas

<!-- description: O que o servidor do time faz hoje para quem analisa a ferramenta: onde roda, login, papéis, auditoria, retenção, cadeia de suprimentos e limites. -->

Esta página é para quem analisa uma ferramenta antes de uma empresa usá-la: times de plataforma, segurança e conformidade. Ela lista o que o servidor do time faz hoje e onde cada controle está descrito e testado. Ela não alega nenhuma certificação. A lista de aprovação em [SECURITY-HOMOLOGATION.md](../SECURITY-HOMOLOGATION.md) marca cada controle como feito, configurado, por conta de quem opera ou planejado, e a primeira linha dela diz que a aprovação está pendente.

Tudo aqui vale para o `mitoshi server`. Na máquina de uma pessoa não há login: o servidor só escuta nela e usa o token dela.

## Onde roda

- Um programa só. `mitoshi server` é o mesmo executável da linha de comando. A imagem de contêiner é distroless e roda sem um shell.
- O estado fica no Postgres 14 ou mais novo. Um armazenamento compatível com S3 (ou uma pasta em uma máquina), se você quiser, guarda os logs dos jobs; no início ele está desligado. Veja [Instalar em um servidor](../DEPLOY.md).
- Nos seus servidores. Nada é enviado a um serviço do Mitoshi mantido por um fornecedor. O GitHub, o seu provedor de identidade e qualquer cliente de IA que você conectar têm os próprios caminhos de dados.
- O GitHub Enterprise Server e o GHE.com funcionam pelo endereço da API.
- Ele roda sem acesso à internet: imagens do seu próprio registro, certificados da sua própria autoridade, e um teste que prova com quais endereços o servidor fala. Veja [Sem acesso à internet](../DEPLOY.md#without-internet-access).
- Rode com Docker Compose, Helm (com a política de rede ligada desde o início), systemd ou o blueprint do Render. Várias réplicas trabalham como um servidor só com `ha.enabled` no chart: veja [Várias réplicas](../DEPLOY.md#several-replicas).

## Identidade e acesso

- As pessoas entram com o GitHub OAuth ou com qualquer emissor OpenID Connect: Okta, Keycloak, Microsoft Entra ID ou Google Workspace. Na volta do login são conferidos um estado de uso único, PKCE S256, nonce, emissor, audiência e validade.
- Os papéis vêm dos grupos do provedor de identidade, dos times e das organizações do GitHub ou de domínios de e-mail conferidos. Os papéis prontos são `viewer`, `maintainer`, `admin` e `auditor`; um arquivo de política acrescenta os seus.
- Um repositório só é mostrado quando o GitHub diz que a pessoa consegue lê-lo e as regras permitem a ação. A resposta, quando nada diz o contrário, é não. As duas checagens rodam em cada pedido, também nas transmissões ao vivo.
- Os dados são separados pelo dono do repositório. Todas as tabelas no Postgres exigem segurança por linha, e o servidor se recusa a iniciar com um papel do banco que é superusuário ou consegue contorná-la.
- Quem não tem uma ação vê `404` nas rotas de administração, então a rota não se revela.
- As sessões têm uma duração máxima e, se você quiser, um limite de inatividade, mudam de identificador quando o papel muda e terminam na hora em uma saída, uma revogação ou uma desativação ou exclusão por SCIM.
- Tokens de acesso pessoais e contas de serviço substituem os segredos divididos na automação: escopos (`read`, `ingest`, `metrics`, `admin`), limites de repositório, uma validade obrigatória (90 dias no início, no máximo 365), a hora do último uso, a lista e a revogação pela própria pessoa e por administradores, cada criação, revogação e recusa na auditoria, os tokens de uma pessoa revogados com a desativação por SCIM ou com a revogação da sessão por um administrador, e os segredos guardados só como SHA-256 e mostrados uma vez. Um token nunca passa do papel do dono, e uma conta de serviço age com um vínculo de papel configurado ([AUTH.md](../AUTH.md#api-tokens)).
- O provisionamento por SCIM 2.0 (`/scim/v2`: pessoas, grupos, filtros, paginação, `PATCH` como o Okta e o Entra ID enviam) mantém o cadastro igual ao do provedor de identidade, e `identity.scim_group_roles` transforma um grupo em papéis. Cada escrita entra na auditoria.
- Os vínculos de acesso são trocados por um endereço de administração, e cada mudança entra na auditoria. Com as configurações no banco eles também têm versões, e uma edição ao mesmo tempo é recusada em vez de apagar a outra.

Veja [Login e acesso](07-auth-and-access.md) e [AUTHZ.md](../AUTHZ.md).

## Auditoria e conformidade

- Cada entrada, decisão das regras, mudança administrativa, credencial recusada e limpeza por retenção escreve uma linha de auditoria com quem, a ação, o alvo, o id do pedido e o endereço de origem. As mudanças administrativas trazem os hashes de antes e de depois, nunca os valores.
- Cada dono tem a própria corrente de hashes. No Postgres, um gatilho só deixa acrescentar linhas, e o papel do aplicativo não consegue apagá-las. `GET /api/admin/audit/verify` percorre a corrente e diz qual é a primeira linha quebrada. A corrente deixa uma edição evidente, mas não impede alguém que reescreva o armazenamento inteiro: guarde o último hash fora do servidor para perceber isso.
- A exportação da auditoria sai em CSV ou NDJSON, precisa das permissões de auditoria e de exportação e escreve antes a própria linha de auditoria.
- O registro de auditoria também sai à medida que é escrito: syslog sobre TLS, linhas JSON por HTTPS com um token, ou logs do OpenTelemetry. A entrega acontece pelo menos uma vez e na ordem de cada corrente, uma falta é anunciada, e o servidor diz o quanto cada envio está atrasado. Veja [Envio da auditoria](../GOVERNANCE.md#audit-stream).
- A página de conformidade mostra a versão e o commit do build, o estado da prova de origem, um resumo do SBOM e a política de dependências. Ela é uma evidência para analisar, não uma certificação.
- O apagamento de dados responde ao art. 18 da LGPD e ao art. 17 do GDPR: um administrador consegue apagar uma pessoa, um repositório ou uma organização em **Settings, Access, Erase** ou por `POST /api/admin/erasure/{user,repo,org}`. Cada pedido pode ser um ensaio, que devolve o número de linhas por tabela e de objetos guardados; o de verdade precisa do nome digitado, entra na auditoria com quem, o quê e quantos (nunca com o conteúdo apagado) e pode ser repetido sem risco. Apagar uma pessoa mantém a corrente da auditoria verificável: as linhas dela ficam com um pseudônimo no lugar do login. Veja [Governança](../GOVERNANCE.md#data-erasure).
- A retenção é uma opção para cada tipo de dado. No início são 365 dias para as execuções, 30 para as medições, 7 para os logs e 365 para a auditoria; `-1` guarda um tipo para sempre.

Veja [Governança](../GOVERNANCE.md).

## Cadeia de suprimentos

- As versões foram feitas para trazer hashes, assinaturas sem chave, atestados de origem do build e SBOMs, e você as confere com `gh attestation` e `cosign` ([VERIFY.md](../VERIFY.md)). Nenhuma versão foi publicada ainda.
- Um build com a tag `sbom` leva o SBOM dentro dele para a página de conformidade; os arquivos de uma versão trazem o SBOM ao lado do programa.
- As dependências só têm licenças permissivas, com a biblioteca padrão em primeiro lugar. [DEPENDENCIES.md](../DEPENDENCIES.md) revisa cada uma das diretas.
- O alvo SLSA Build L3 está na lista como planejado. Nenhum nível de build é alegado.

## Proteção do navegador e da rede

- Uma Content Security Policy estrita, sem script nem estilo dentro da página, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, COOP e CORP, HSTS com TLS, e `no-store` nos caminhos da API e do login.
- Todo pedido que muda algo e leva o cookie da sessão precisa de um `Origin` da mesma origem. Os endereços de login têm um limite de tentativas por endereço de rede.
- Com HTTPS os nomes dos cookies começam com `__Host-`: o navegador só os aceita deste host, então outro site do mesmo domínio não consegue plantar uma sessão.
- Os webhooks do GitHub são conferidos com HMAC-SHA256 em tempo constante, e uma entrega repetida é reconhecida pelo id. Os samplers se identificam com o token OIDC do próprio job do Actions.

## O assistente de IA e o MCP

- O servidor MCP e o assistente opcional só leem. Eles chamam as mesmas ferramentas, com as mesmas checagens por repositório e as mesmas linhas de auditoria que uma pessoa conectada.
- O assistente começa desligado em dois níveis, o de quem opera e o da organização, e precisa da ação `use_ai`. Cada resposta entra na auditoria com os hashes do pedido e da resposta já sem os segredos.
- O texto dos logs só chega a um modelo dentro de um envelope fixo de dados em que não se confia, sem os segredos e cortado em um limite de bytes.

Veja [O assistente](18-ai-assistant.md) e [Agentes](15-agents.md).

## O que não é alegado

- Nenhuma certificação, nenhum atestado de conformidade nem um nível SLSA alcançado.
- A lista de aprovação mostra o que falta, por exemplo builds reproduzidos por terceiros e uma avaliação do ASVS requisito por requisito.
- Várias réplicas começam desligadas. Com `ha.enabled` no chart elas trabalham como um servidor só, o que um teste prova com dois processos em um Postgres; o que elas não dividem está em [Várias réplicas](../DEPLOY.md#several-replicas).
- Sem o SCIM, uma mudança de grupo no provedor de identidade vale no próximo login. Uma saída lá encerra a sessão aqui quando o provedor envia o back-channel logout.
