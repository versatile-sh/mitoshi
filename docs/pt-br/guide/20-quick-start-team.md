# Começar (com o time)

<!-- description: Registre uma GitHub App que só lê, preencha a configuração do Docker Compose e rode um Mitoshi para o time, com Postgres, login e webhooks. -->

Rode um só Mitoshi para a organização inteira: um servidor com Postgres, uma GitHub App que só lê, login e webhooks. Este é o caminho mais curto, com Docker Compose. Os outros destinos (systemd, Helm, Render) estão em [Deploy Mitoshi](../../DEPLOY.md); a lista completa das chaves está no [guia do servidor do time](../../guide/06-team-server.md).

Para uma pessoa em uma máquina, use o [começo local](02-quick-start-local.md).

## O caminho curto: modo simples

Três linhas de YAML, um comando, um login. Cada pessoa vê então só os repositórios da sua organização que a própria conta do GitHub dela pode ler. Não há arquivo de política nem vínculos para escrever.

```yaml
public_url: https://mitoshi.acme.com
org: acme
```

Salve como `server.yaml`, defina `MITOSHI_STORE` ou acrescente `store:` com o Postgres quando quiser que o histórico sobreviva a reinícios, e então rode:

```sh
mitoshi server --config server.yaml --setup
```

O comando imprime em stderr um endereço de configuração que só serve uma vez (vale por uma hora e não dá para adivinhar). Abra, escolha a organização ou o seu usuário como dono da nova GitHub App e aprove no GitHub. O GitHub entrega o id da App, a chave privada, o cliente OAuth e o segredo do webhook direto ao servidor: nada é colado à mão. Eles são gravados em um diretório `secrets/` ao lado do arquivo (`setup.secrets_dir` muda o lugar; diretório `0700`, arquivos `0600`, nunca em log), e o `server.yaml` recebe os campos que não são secretos e os caminhos. Depois instale a App na organização (a página tem o link) e reinicie `mitoshi server --config server.yaml`.

Você também pode dispensar o `--setup`: uma configuração sem `github.app_id` e sem `github.client_id` começa a configuração sozinha.

O que o modo simples dá:

| Chave | Padrão | Significado |
|---|---|---|
| `org` | nenhum | Uma organização ou uma lista. Atalho para `repos: ["acme/*"]` mais `discover.orgs: ["acme"]` |
| `access.default_role` | `viewer` | Papel de toda pessoa que entra: `viewer`, `maintainer` ou `none` (nega a todos, menos a `access.admins`) |
| `access.admins` | nenhum | Usuários do GitHub que recebem `admin` (Settings, Access e o registro de auditoria) |

A permissão de leitura do GitHub continua sendo o teto: quem não pode ler um repositório no GitHub recebe `404` para ele, qualquer que seja o papel. `viewer` lê execuções, amostras e análises; defina `default_role: maintainer` para permitir também as exportações e o assistente. Quando uma pessoa não vê nada, `GET /api/config` diz o motivo em `empty_reason` ([contrato](../../CONTRACT.md)) e o painel mostra a tela vazia correspondente.

Pergunte por que uma pessoa pode ou não ler um repositório:

```sh
mitoshi access explain --config server.yaml --user alice --repo acme/web
```

Ele imprime se permite ou nega e a regra que decidiu. Com uma GitHub App configurada, também pergunta ao GitHub qual é a permissão da pessoa no repositório; sem ela, diz que esse passo não foi conferido.

Empresas com um provedor de identidade continuam com vínculos e arquivos de política: [login e acesso](../../guide/07-auth-and-access.md). O resto desta página é o caminho completo, com Docker Compose, Postgres e uma App registrada à mão.

## Você precisa de

- Uma máquina que rode Docker Compose e um endereço HTTPS público para ela. O arquivo do Compose escuta em `127.0.0.1`, então coloque um proxy TLS na frente.
- Direitos de dono na organização do GitHub, para criar e instalar uma App.
- Uma cópia deste repositório, ou só do diretório `deploy/`.

## 1. Registre a GitHub App

`deploy/github-app/manifest.json` é o manifesto da App. As permissões dele são só de leitura. Copie, troque os endereços de exemplo pelo seu endereço público e crie a App a partir dele no GitHub. Depois:

1. Gere uma chave privada e guarde como `github-app.pem`.
2. Defina o endereço do webhook como `https://<your-host>/api/webhook` e um segredo longo e aleatório.
3. Instale a App na organização e anote o id da instalação.

Detalhes: [Registering the GitHub App](../../DEPLOY.md#registering-the-github-app).

## 2. Preencha a configuração

```sh
cd deploy/compose
cp .env.example .env
```

Coloque os segredos em `.env`: `POSTGRES_PASSWORD`, `MITOSHI_WEBHOOK_SECRET`, `MITOSHI_CLIENT_SECRET` e `MITOSHI_SESSION_KEY` (pelo menos 32 bytes aleatórios, por exemplo de `openssl rand -hex 32`). Segredos nunca vão em `server.json`; o arquivo só cita os nomes das variáveis.

Em `server.json`, defina `public_url`, `github.client_id` e `repos` (os repositórios ou donos que o servidor pode seguir). Para ler por meio da App, acrescente `app_id`, `installation_id` e `"private_key_file": "/run/secrets/github-app.pem"` em `github`, deixe a chave legível para o uid 65532 e inicie com o arquivo extra da chave:

```sh
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

Sem a chave da App, `docker compose up -d` inicia o servidor só com os valores de exemplo.

## 3. Confira

```sh
curl -fsS https://<your-host>/healthz
curl -fsS https://<your-host>/readyz
```

`/healthz` diz se o processo está vivo e nunca toca no banco de dados. `/readyz` testa o Postgres. As migrações rodam no início.

## 4. Entre e olhe

Abra `https://<your-host>`. Com o login do GitHub, cada pessoa vê os repositórios que a própria conta dela pode ler, dentro da lista `repos` ([busca de repositórios](../../guide/06-team-server.md#repository-discovery)). Papéis e política se somam a isso: [login e acesso](../../guide/07-auth-and-access.md).

Abra **Settings, Integrations**. Cada repositório seguido mostra se é alimentado por webhook ou por consultas e quando chegou a última entrega; veja [fontes de dados](../../guide/22-data-sources.md). O estado Webhook confirma que a App e o segredo estão certos.

## 5. Adicione o sampler

Os samplers enviam ao servidor com o token OIDC do próprio job, então nenhum segredo compartilhado fica em um workflow.

```yaml
permissions: { contents: read, actions: read, id-token: write }
steps:
  - uses: versatile-sh/mitoshi/action@<commit-sha>
    with:
      relay: otlp
      endpoint: https://<your-host>
```

A entrada `audience` da action precisa ser igual a `oidc.audience` do servidor (padrão `mitoshi`). Mais em [o sampler](../../guide/04-sampler-action.md).

## Depois

- Use um banco de dados gerenciado e mais réplicas: [Deploy Mitoshi](../../DEPLOY.md).
- Configure o login único e os papéis: [login e acesso](../../guide/07-auth-and-access.md).
- Revise o que é guardado e por quanto tempo: [modelo de segurança](../../SECURITY-MODEL.md) e [auditoria e governança](../../GOVERNANCE.md).
