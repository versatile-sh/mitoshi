# Começar (com o time)

<!-- description: Um Mitoshi para a organização inteira: duas linhas de configuração, um comando, e cada pessoa entra com a conta do GitHub. -->

As pessoas entram com a conta do GitHub, e cada uma vê só os repositórios da sua organização que essa conta pode ler.

Para uma pessoa em uma máquina, use o [começo local](02-quick-start-local.md).

## O caminho curto: modo simples

Você precisa de uma máquina com um endereço HTTPS público, do direito de instalar uma App na organização do GitHub e do programa, que você compila como no [começo local](02-quick-start-local.md#1-build-it). Depois são duas linhas de configuração, um comando e um login.

Salve as duas linhas como `server.yaml`:

```yaml
public_url: https://mitoshi.acme.com
org: acme
```

Comece a instalação:

```sh
mitoshi server --config server.yaml --setup
```

1. O terminal imprime um endereço. Ele só serve uma vez, vale por uma hora, e ninguém consegue adivinhar qual é. Abra.
2. Escolha a sua organização, ou o seu próprio usuário, como dona de uma nova GitHub App e aprove no GitHub. É com a App que o servidor lê o GitHub, e ela só pode ler. O GitHub entrega as chaves direto ao servidor, então não há nada para copiar.
3. Instale a App na organização. A página tem o link.
4. Inicie o servidor de novo, agora sem `--setup`.

Pronto. Abra o seu endereço e entre com o GitHub.

### Bom saber

- **As chaves** ficam em `secrets/`, ao lado do arquivo (`setup.secrets_dir` muda o lugar). Só o usuário que roda o servidor pode ler (pasta `0700`, arquivos `0600`), e elas nunca aparecem em um log. O `server.yaml` recebe só os caminhos delas e o que não é segredo.
- **O histórico** fica na memória e some quando o servidor reinicia. Para guardar, acrescente `store` ao arquivo, com o endereço `postgres://` de um banco de dados, ou com `file:` e uma pasta.
- **O endereço.** O servidor escuta em `127.0.0.1:8080`, então coloque um proxy com TLS na frente dele. Ele também pode servir HTTPS sozinho, com `listen`, `tls_cert` e `tls_key` ([guia do servidor do time](../../guide/06-team-server.md#config-file)).
- **A instalação começa sozinha** quando o arquivo não tem `github.app_id` nem `github.client_id`, mesmo sem `--setup`.

### Quem pode ver e fazer o quê

| Chave | Padrão | Significado |
|---|---|---|
| `org` | nenhum | Uma organização ou uma lista. É a forma curta de `repos: ["acme/*"]` e `discover.orgs: ["acme"]` |
| `access.default_role` | `viewer` | O que toda pessoa que entra pode fazer. Um `viewer` olha execuções, medições e análises, um `maintainer` também pode exportar, usar o assistente e agir no GitHub, depois que você liga isso, e `none` deixa todo mundo de fora, menos `access.admins` |
| `access.admins` | nenhum | Os usuários do GitHub que recebem `admin`: Settings, Access e o registro de auditoria |

Um papel nunca abre mais do que o GitHub abre. Quem não pode ler um repositório no GitHub recebe `404` para ele aqui também. Quando uma pessoa não vê nada, a página diz por quê, e `GET /api/config` traz o motivo em `empty_reason` ([contrato](../../CONTRACT.md)).

Para perguntar por que uma pessoa pode ou não ler um repositório:

```sh
mitoshi access explain --config server.yaml --user alice --repo acme/web
```

Ele imprime a resposta e a regra que decidiu. Com uma GitHub App, também pergunta ao GitHub o que essa pessoa pode fazer no repositório. Sem ela, diz que não conferiu isso.

A sua empresa entra com Okta, Keycloak, Microsoft Entra ID ou Google? Então os papéis vêm dos seus grupos: veja [login e acesso](../../guide/07-auth-and-access.md).

## Adicione CPU e memória

Esta parte é opcional e funciona com qualquer forma de instalar o servidor. O sampler é um programa pequeno que roda dentro de um job e mede o que cada etapa usa. Inicie no começo do job e encerre no fim:

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      setup-go: "true"
      relay: otlp
      endpoint: https://<your-host>
  # as etapas do seu job
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    if: always()
    with:
      command: stop
```

O `relay` é o caminho por onde as medições saem do job, e `otlp` envia tudo direto para o seu servidor. O job prova quem ele é com um token que o GitHub cria só para essa execução (OIDC), então nenhuma senha fica no workflow. A entrada `audience` da action precisa ser igual a `oidc.audience` do servidor; as duas valem `mitoshi` quando você não muda nada. Mais em [o sampler](04-sampler-action.md).

## Para Docker Compose, ou uma App registrada à mão

Você só precisa desta parte quando o servidor e o Postgres dele têm de rodar no Docker Compose, ou quando as regras da sua empresa pedem que uma pessoa registre a GitHub App e guarde as chaves. Para os outros, o caminho termina acima. Para systemd, Helm ou Render, veja [Deploy Mitoshi](../../DEPLOY.md); cada chave do arquivo está no [guia do servidor do time](../../guide/06-team-server.md).

Você precisa de:

- Uma máquina com Docker Compose e um endereço HTTPS público. O arquivo do Compose só escuta em `127.0.0.1`, então coloque um proxy com TLS na frente.
- Os direitos de dono na organização do GitHub, para criar e instalar uma App.
- Uma cópia deste repositório, ou só da pasta `deploy/`.

### 1. Registre a GitHub App

`deploy/github-app/manifest.json` é o manifesto da App: o arquivo que diz ao GitHub o nome dela, os endereços e o que ela pode fazer. Ele só pede leitura. Copie, coloque o seu endereço no lugar dos exemplos e crie a App no GitHub a partir dele. Depois:

1. Gere uma chave privada e guarde como `github-app.pem`.
2. Defina o endereço do webhook como `https://<your-host>/api/webhook`, com um segredo longo e aleatório. Um webhook é a mensagem que o GitHub envia ao servidor quando uma execução começa, avança ou termina.
3. Instale a App na organização e anote o id da instalação.

Detalhes: [Registering the GitHub App](../../DEPLOY.md#registering-the-github-app).

### 2. Preencha a configuração

```sh
cd deploy/compose
cp .env.example .env
```

Os segredos vão em `.env`: `POSTGRES_PASSWORD`, `MITOSHI_WEBHOOK_SECRET`, `MITOSHI_CLIENT_SECRET` e `MITOSHI_SESSION_KEY` (pelo menos 32 bytes aleatórios, por exemplo de `openssl rand -hex 32`). Eles nunca vão em `server.json`, que só cita os nomes das variáveis.

Em `server.json`, defina `public_url`, `github.client_id` e `repos`, os repositórios ou donos que o servidor pode seguir. Para ler o GitHub com a App, acrescente `app_id`, `installation_id` e `"private_key_file": "/run/secrets/github-app.pem"` em `github`. Depois deixe o usuário do container (uid 65532) ler a chave e inicie:

```sh
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

Sem a chave de uma App, `docker compose up -d` inicia o servidor só com os valores de exemplo.

### 3. Confira

```sh
curl -fsS https://<your-host>/healthz
curl -fsS https://<your-host>/readyz
```

`/healthz` diz que o servidor está vivo e nunca toca no banco de dados. `/readyz` pergunta também ao Postgres. As mudanças no banco são feitas quando o servidor inicia.

### 4. Entre e olhe

Abra `https://<your-host>`. Com o login do GitHub, cada pessoa vê os repositórios que a própria conta dela pode ler, entre os que estão em `repos` ([busca de repositórios](../../guide/06-team-server.md#repository-discovery)). Os papéis e as regras se somam a isso: [login e acesso](../../guide/07-auth-and-access.md).

Depois abra **Settings, Connections, Integrations**. A página diz como cada repositório é lido e quando chegou o último evento. "GitHub sends its events" quer dizer que a App e o segredo dela estão certos; veja [fontes de dados](../../guide/22-data-sources.md).

## Depois

- Use um banco de dados gerenciado e mais servidores: [Deploy Mitoshi](../../DEPLOY.md).
- Configure o login único e os papéis: [login e acesso](../../guide/07-auth-and-access.md).
- Veja o que é guardado e por quanto tempo: [modelo de segurança](../../SECURITY-MODEL.md) e [auditoria e governança](../../GOVERNANCE.md).
