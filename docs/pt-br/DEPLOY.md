# Instalar em um servidor

<!-- description: Rode o Mitoshi na sua máquina, em um servidor com Postgres ou no Kubernetes: configuração, réplicas, o GitHub App, backups e atualizações. -->

São três jeitos de rodar, de uma pessoa a um time inteiro. Todos os exemplos usam endereços de mentira e segredos vazios: preencha-os no seu cofre de segredos, nunca em um arquivo que você versiona.

| Modo | Comando | Dados | Quem entra |
| --- | --- | --- | --- |
| Na sua máquina | `mitoshi serve --open` ou `watch <run-url>` | uma pasta na sua máquina, ou só a memória | o seu próprio token, que fica no programa e nunca vai para o navegador |
| Um servidor | `mitoshi server --config config.json` | Postgres | GitHub App, sessões, OIDC para as medições |
| Kubernetes | O chart Helm em `deploy/helm/mitoshi` | Postgres | igual |

## Na sua máquina

```sh
export GH_TOKEN=...            # or rely on `gh auth token`
mitoshi serve --repo example-org/example-repo --open
mitoshi watch https://github.com/example-org/example-repo/actions/runs/123
```

O servidor só escuta em `127.0.0.1:7788`. O que ele leu fica em `~/.local/state/mitoshi/store` e continua lá depois de reiniciar. `--store file:<dir>` usa outra pasta, e `--store memory` não guarda nada: veja [o que fica guardado](guide/33-which-repositories-appear.md#what-is-kept). A pasta tem uma subpasta por `owner/name` com arquivos JSONL em que só se acrescenta (`runs.jsonl`, `analyses.jsonl`, `samples/`), mais o `audit.jsonl` na raiz. Os arquivos têm o modo `0600`, e as pastas, `0700`. Só um processo por vez pode usar uma pasta.

A imagem de container inicia o servidor de um time. Para usar sozinho, dê a ela o comando `serve`: veja [o início rápido](guide/02-quick-start-local.md#other-ways-to-install-it).

## Configuração

`deploy/config/server.example.json` lista todas as chaves. Os valores que são segredos nunca ficam no arquivo: ele diz o nome da variável de ambiente (`webhook_secret_env`, `client_secret_env`, `session_key_env`) ou o caminho de um arquivo (`private_key_file`).

| Chave | Significado |
| --- | --- |
| `listen`, `public_url` | O endereço em que ele escuta e o endereço HTTPS de fora (usado na volta do login) |
| `tls_cert`, `tls_key` | Serve TLS direto. Deixe vazio atrás de um proxy que já termina o TLS |
| `trusted_proxies` | As faixas CIDR cujos cabeçalhos `X-Forwarded-*` são aceitos |
| `store` | `memory`, `file:<dir>` ou um endereço `postgres://` |
| `repos` | Os repositórios (ou donos) de que o servidor aceita eventos |
| `retention_days` | `samples` (no início 30) e `analyses` (no início 365); zero escolhe o valor do início. Veja [Retenção](SECURITY-MODEL.md#retention) |
| `github` | O endereço da API, o id do App, o arquivo da chave privada, o id da instalação, o segredo do webhook e o cliente OAuth |
| `session_key_env` | O nome da variável que guarda pelo menos 32 bytes aleatórios, com que os cookies de sessão são assinados |
| `oidc` | O emissor e a audiência que os tokens dos samplers têm de trazer. O emissor começa como o que pertence a `github.api_url`, então só os jobs daquele GitHub podem enviar. A audiência começa como `mitoshi`; a entrada `audience` da action do sampler (opção `--audience`, variável `MITOSHI_AUDIENCE`) tem de ser igual, senão o envio por OTLP recebe 401 e o painel fica vazio |
| `ai` | Os provedores do assistente e os valores do início; as chaves são citadas pelo nome da variável de ambiente. Veja [Configuração](CONFIG.md#ai-server-config-only) |

O endereço do banco aceita um parâmetro a mais, `mitoshi_role=<role>`. O servidor se conecta como dono do esquema, roda as migrações que traz com ele e depois passa para esse papel com `SET ROLE` em cada conexão. Use `mitoshi_role=mitoshi_app` (criado pelas migrações): esse papel não tem `BYPASSRLS`, então a segurança por linha sempre vale para as consultas do próprio servidor. Não ponha uma senha no endereço; defina `PGPASSWORD` (ou um `~/.pgpass`).

## Postgres

- Versão 14 ou mais nova; o CI testa com a 17.
- Crie um banco e um papel dono que **não** seja superusuário (um superusuário contorna a segurança por linha quando é o papel conectado, e o dono precisa de `CREATEROLE` para a primeira migração criar ou renomear `mitoshi_app`).
- As migrações rodam no início, com uma trava (modo `auto`); veja [Modos de migração](#migration-modes-and-the-migrate-command) para rodá-las como um job à parte. As versões aplicadas ficam em `schema_migrations`.
- Em `audit` só se acrescenta: o papel do aplicativo só tem `SELECT` e `INSERT` nela, e gatilhos recusam `UPDATE`, `DELETE` e `TRUNCATE` até para o dono. Para ir além, tire `TRUNCATE` e `DROP` de todos, menos de um papel de emergência.

```sql
CREATE ROLE mitoshi_owner LOGIN CREATEROLE PASSWORD '<from your secret store>';
CREATE DATABASE mitoshi OWNER mitoshi_owner;
```

### Modos de migração e o comando migrate

`platform.postgres.migrate` escolhe o que um servidor faz com o esquema do banco: `auto` (o do início, descrito acima), `verify` ou `off`. Com `verify` os pods nunca mudam o esquema: rode `mitoshi migrate --config server.json` (ou `--store <dsn>`, ou `MITOSHI_STORE`) como um job, com a credencial do dono do esquema, antes de publicar a versão nova. O comando usa a mesma trava, aplica o que falta, imprime as versões que aplicou e termina com 0; uma segunda vez não faz nada, e duas ao mesmo tempo aplicam cada versão uma vez só. Use `direct_dsn` quando `store` passa por um pooler de transações, porque a trava precisa de uma sessão só.

Um arquivo de migração chamado `NNNN_name.notx.sql` roda comando por comando fora de uma transação, então pode ter `CREATE INDEX CONCURRENTLY` ou a troca de uma tabela por uma cópia. Ele tem de poder rodar de novo sem problema (`IF NOT EXISTS`, ou o próprio `BEGIN` … `COMMIT`, que também escreve a linha dele em `schema_migrations`). Não rode migrações `.notx.sql` com `auto` em uma tabela grande: o pod espera por elas.

### pgvector para embeddings

Só quando `ai.retrieval.embeddings.enabled` está ligado ([CONFIG](CONFIG.md#retrieval)); a busca por palavras não precisa de nada daqui.

- Instale a extensão `pgvector`, versão 0.8 ou mais nova (a opção de varredura iterativa do HNSW, `hnsw.iterative_scan`, precisa dela), em um esquema que esteja no `search_path` do papel do aplicativo (no início `public`). Ela tem a licença do PostgreSQL.
- A migração dos vetores, `0019_chunk_embeddings.notx.sql`, fica separada do conjunto principal e só é aplicada quando os embeddings estão ligados: pelo servidor no modo `auto`, ou por `mitoshi migrate --config server.json` (a configuração tem de ligar os embeddings) no modo `verify`. Ela roda `CREATE EXTENSION IF NOT EXISTS vector`, então crie a extensão antes como superusuário ou deixe o papel dono criá-la (uma extensão confiável em um Postgres gerenciado). Os números do conjunto principal podem ter buracos (este arquivo é o 0019): aplica-se todo arquivo que o programa traz e que falta em `schema_migrations`, na ordem das versões, sem nunca exigir números seguidos.
- O índice HNSW é criado por modelo e dimensão (um índice parcial em `model` e `dim`) pela função `chunk_embeddings_ensure_index`, que roda com `SECURITY DEFINER`, na primeira vez em que um modelo é usado, e prende por pouco tempo a escrita de uma parte vazia da tabela. Mudar `model` ou `dimensions` não precisa de migração: a fila calcula tudo de novo, e as linhas antigas são apagadas quando as novas estão completas. Os índices parciais antigos ficam e não custam nada.
- Memória: um índice HNSW quer caber em `shared_buffers`; conte com cerca de `dimensions * 4` bytes por linha de log indexada, mais o que o grafo ocupa.

### Fila, escolha do líder e avisos entre réplicas

`platform.queue`, `platform.leader` e `platform.bus` (os três começam desligados, veja [CONFIG](CONFIG.md#server-platform-keys)) são as peças que coordenam mais de um pod. Duas tarefas têm um líder: `poller` lê as execuções do GitHub, e `audit-stream` envia o [registro de auditoria](GOVERNANCE.md#audit-stream) a outros sistemas. A fila cuida de guardar os logs dos jobs, de compactar as medições e dos embeddings, quando eles estão ligados.

- **Conexões de sessão.** `LISTEN` e as travas de sessão vivem em uma conexão só. Atrás de um PgBouncer no modo de transação elas falham sem avisar, então ponha em `platform.postgres.direct_dsn` um endereço direto ou no modo de sessão. Os avisos usam uma conexão dessas por pod, e a escolha do líder, uma por tarefa que o pod disputa. A fila usa as conexões normais e funciona atrás de um pooler.
- **Fila.** A tabela `jobs`, da migração `0011_jobs.sql`. É uma tabela do *sistema*: a segurança por linha é obrigatória, com uma regra que só aceita os escopos `_system` e `*`, porque as linhas dela guardam ids e dados fechados (no máximo 64 KiB), nunca o conteúdo de uma execução. Antes de tocar nos dados de um dono, quem processa entra de novo no contexto dele. A entrega acontece pelo menos uma vez: quando quem processa morre, ou fica sem dar sinal por `lease_s`, outro roda o job dele, então repetir um job não pode ter efeito a mais. Um job que falha tenta de novo com esperas cada vez maiores (5 s, dobrando até 1 h) e vira `dead` depois de `max_attempts`; esses ficam guardados por 14 dias. Um job que deu certo é apagado. As métricas: `mitoshi_queue_depth{queue,state}`, `mitoshi_queue_job_seconds{kind}`, `mitoshi_queue_dead_total{kind}`.
- **Escolha do líder.** Quando a conexão cai, o servidor do banco libera a tarefa na hora, mas o líder antigo só percebe na próxima checagem (no máximo `retry_s` mais o limite da consulta), então ele ainda pode agir por um momento. O trabalho de um líder tem de poder se repetir e ser protegido por uma revisão. A métrica: `mitoshi_leader{role}`.
- **Avisos.** Um `NOTIFY` é uma dica, entregue no máximo uma vez, só a quem está conectado e só quando a transação que o publicou termina. Ele leva só ids e tem no máximo 2 KiB, muito abaixo do limite de 8 KB do `NOTIFY`. Quem recebe sempre lê de novo pelo caminho normal, com as permissões, e entende um evento `resync`, enviado cada vez que alguém começa a escutar, como "leia tudo de novo". As métricas: `mitoshi_bus_notifications_total{kind}`, `mitoshi_bus_resyncs_total`.

### O papel com que o servidor roda

Para manter a credencial do dono fora dos pods, rode as migrações como um job e deixe os pods se conectarem com um papel que não pode mudar o esquema:

```sql
CREATE ROLE mitoshi_runtime LOGIN PASSWORD '<from your secret store>';
GRANT mitoshi_app TO mitoshi_runtime;
```

Aponte `store` para esse usuário, com `mitoshi_role=mitoshi_app`, e use `migrate: verify`. Ele só lê e escreve as tabelas através de `mitoshi_app` (a segurança por linha vale), lê `schema_migrations` e roda as funções das partições, que são `SECURITY DEFINER`. Atrás de um pooler de transações, deixe `mitoshi_role` de fora e confie só na participação no papel, porque `SET ROLE` é um estado da sessão; o escopo do dono usa `set_config(..., true)` em cada transação e funciona com um pooler.

### Atualizar um banco de antes da troca do nome dos papéis

As versões de antes da troca usavam papéis e um parâmetro no endereço com o prefixo `va_` (o papel dono, o papel do aplicativo e o parâmetro da consulta). A migração `0003_rename_app_role` troca o nome do papel do aplicativo para `mitoshi_app` no lugar, então as permissões e as regras de segurança por linha são mantidas. A migração `0027_app_role_grants` dá depois a `mitoshi_app` as permissões nas tabelas do esquema original, para que um segundo banco em um cluster onde o papel já existe não fique sem elas. Faça estes passos em ordem:

1. Como superusuário, troque o nome do papel dono enquanto nenhuma sessão o usa: `ALTER ROLE <old owner> RENAME TO mitoshi_owner;`. O Postgres se recusa a trocar o nome do papel conectado, e uma senha guardada com SCRAM tem de ser definida de novo depois: `ALTER ROLE mitoshi_owner PASSWORD '<from your secret store>';`.
2. Troque o usuário do endereço para `mitoshi_owner` e o parâmetro da consulta para `mitoshi_role=mitoshi_app`, e faça o mesmo no compose, nos valores do Helm e no Render.
3. Inicie o servidor novo. A migração troca o nome do papel do aplicativo com a trava; pare antes as réplicas antigas, porque as conexões guardadas delas usam o nome antigo.

## Armazenamento de arquivos grandes

Os logs guardados dos jobs (e, mais tarde, artefatos grandes) ficam atrás de `platform.blobs`; as chaves estão em [CONFIG.md](CONFIG.md#blob-store-and-job-logs). Ele começa desligado. Os objetos têm o nome tirado do conteúdo, no caminho `t/<tenant>/<kind>/<sha256>`, então um dono nunca divide um objeto com outro.

- `file`: uma pasta em um volume permanente (`0700`). Só para uma máquina; use em uma instalação de um nó ou em um teste.
- `s3`: um bucket privado. Dê o acesso ao pod por IRSA ou por um papel da instância (`credentials: chain`), limitado a `s3:PutObject`, `s3:GetObject`, `s3:DeleteObject` e `s3:ListBucket` nesse bucket e prefixo, mais `kms:GenerateDataKey` e `kms:Decrypt` na chave quando `sse: kms`. As chaves fixas (`credentials: static`) são lidas de variáveis de ambiente cujos nomes você configura; ponha-as em um cofre, nunca no arquivo de configuração.

Uma política do bucket que recusa o que o aplicativo nunca enviaria. Troque o nome do bucket e o ARN da chave:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {"Sid": "DenyInsecureTransport", "Effect": "Deny", "Principal": "*", "Action": "s3:*",
     "Resource": ["arn:aws:s3:::mitoshi-prod", "arn:aws:s3:::mitoshi-prod/*"],
     "Condition": {"Bool": {"aws:SecureTransport": "false"}}},
    {"Sid": "DenyUnencryptedPut", "Effect": "Deny", "Principal": "*", "Action": "s3:PutObject",
     "Resource": "arn:aws:s3:::mitoshi-prod/*",
     "Condition": {"StringNotEquals": {"s3:x-amz-server-side-encryption": "aws:kms"}}}
  ]
}
```

Mantenha o Block Public Access ligado. Acrescente uma regra que apaga os objetos depois do maior `retention.logs_days` mais 7 dias: ela é uma rede de segurança, porque o próprio servidor apaga os objetos vencidos (a limpeza roda a cada hora) e os órfãos (objetos sem nenhuma referência, com mais de 24 horas). Cancele envios em partes que ficaram incompletos depois de 1 dia.

Rede: o pod precisa sair pela porta 443 até o endereço do S3 (e o do KMS). Com a `NetworkPolicy` do Helm ligada, acrescente essa faixa CIDR ou uma regra de saída para ela; no início o chart permite a 443 para qualquer endereço público.

Os downloads passam pelo servidor, com as mesmas checagens de antes. Um endereço assinado (no início 120 s, no máximo 300 s, preso a uma chave, `Content-Disposition: attachment`) só é dado para objetos maiores que `proxy_max_bytes`, e só depois que a linha de auditoria `blob.presign` foi escrita.

Compactar as medições, guardar os logs e fazer a limpeza são jobs (`samples.seal_run`, `samples.seal_idle`, `logs.fetch_store`, `blobs.sweep`) na fila quando `platform.queue.enabled` está ligado, então qualquer réplica pode pegá-los, e cada um tenta de novo com esperas maiores; todas as réplicas põem na fila os que se repetem, com uma chave por intervalo de tempo que evita os iguais. Com a fila desligada, eles rodam em um grupo pequeno e limitado dentro do processo do servidor. Não é preciso instalar mais nada. As métricas: `mitoshi_blob_ops_total{op,result}`, `mitoshi_blob_bytes_total{dir}`, `mitoshi_samples_sealed_total`, `mitoshi_platform_tasks_dropped_total`.

## Um servidor

### Programa e systemd

1. Instale o programa em `/usr/local/bin/mitoshi` (monte antes o painel, `cd web && pnpm install --frozen-lockfile && pnpm build`, e depois rode `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" ./cmd/mitoshi` na raiz do repositório; um programa compilado sem o painel não tem interface e avisa isso no log ao iniciar).
2. Ponha a configuração em `/etc/mitoshi/config.json`, os segredos como linhas `NAME=value` em `/etc/mitoshi/server.env` (`0600`, do root) e a chave do App em `/etc/mitoshi/github-app.pem` (`0600`).
3. No `config.json`, ponha `/run/credentials/mitoshi.service/github-app.pem` em `private_key_file`: a unidade passa a chave por `LoadCredential`, então o usuário do serviço nunca precisa ler `/etc`.
4. Instale `deploy/systemd/mitoshi.service` e rode `systemctl enable --now mitoshi`.

A unidade roda com `DynamicUser`, `ProtectSystem=strict`, `NoNewPrivileges`, um filtro de chamadas do sistema que responde `EPERM` (assim uma chamada recusada, como `setrlimit`, nunca mata o processo) e sem nenhuma capability. `TimeoutStopSec=20s` cobre os 3 s de espera (`/readyz` responde 503) e os 10 s do encerramento. Depois de editar a unidade, rode `systemd-analyze security mitoshi` e inicie-a uma vez em uma máquina de teste antes de levá-la adiante. A unidade é `Type=simple`: faça quem depende dela conferir `/readyz`, e não `After=mitoshi.service`.

### Docker Compose

```sh
cd deploy/compose
cp .env.example .env                   # fill in the secrets: POSTGRES_PASSWORD and the three MITOSHI_ values
$EDITOR server.json                    # public_url, client_id, repos
docker compose up -d
```

O `server.json` que vem junto passa na validação com valores de exemplo e não tem uma chave de GitHub App. Para usar uma instalação do App, acrescente `app_id`, `installation_id` e `"private_key_file": "/run/secrets/github-app.pem"` em `github` e depois dê a chave ao contêiner. A imagem roda com o uid 65532, então ele tem de conseguir ler a chave:

```sh
cp /path/to/app-key.pem github-app.pem
sudo chown 65532:65532 github-app.pem && chmod 400 github-app.pem
docker compose -f docker-compose.yml -f docker-compose.app-key.yml up -d
```

O `/tmp` do servidor é o volume `tmp`, no disco da máquina e não na memória: os arquivos dos relatórios de testes são abertos ali, até 12 GB ao mesmo tempo (veja [Memória e espaço temporário](#memory-and-scratch-space)). O compose não põe um limite nele.

O arquivo do compose prende a porta a `127.0.0.1`: ponha um proxy TLS na frente. Os dois contêineres perdem todas as capabilities e não podem ganhar privilégios, e o servidor tem o sistema de arquivos raiz só para leitura. A imagem oficial `postgres` cria `POSTGRES_USER` como superusuário; aqui isso não é um problema, porque o servidor passa para `mitoshi_app`, mas é melhor um Postgres gerenciado com um dono que não é superusuário.

A imagem é feita por `deploy/Dockerfile` (distroless, sem root). As duas imagens de base estão presas pelo hash (o Dependabot propõe as atualizações). `--build-arg VERSION=X.Y.Z` grava a versão no programa. Para usar um programa de Linux já compilado, use `--target prebuilt --build-arg BINARY=<path inside the build context>`.

### Docker Compose, exemplo com alta disponibilidade

`deploy/compose/docker-compose.ha.yml` roda duas réplicas `server` sobre um estado dividido: Postgres, MinIO como armazenamento compatível com S3 (o bucket é criado por um `minio-init` que roda uma vez) e um nginx, `edge`, que divide os pedidos entre as réplicas e não segura os eventos ao vivo. `server-ha.json` usa `platform.mode: ha`, liga a fila, a escolha do líder, os avisos e o armazenamento S3 e usa `platform.postgres.migrate: verify`; um serviço `migrate`, que roda uma vez, executa antes o `mitoshi migrate` com o login do dono do esquema, então as réplicas nunca mudam o esquema.

```sh
cd deploy/compose
cp .env.example .env                   # also fill MITOSHI_S3_ACCESS_KEY and MITOSHI_S3_SECRET_KEY
docker compose -f docker-compose.ha.yml up -d
```

A ordem do início segue o `depends_on` com a condição de estar pronto: Postgres e MinIO têm de estar saudáveis (`pg_isready`, `mc ready local`), e `minio-init` e `migrate` têm de terminar antes de qualquer réplica começar. A checagem do `edge` consulta `/readyz` através dele. A imagem é distroless e não tem um shell nem um cliente HTTP, então os contêineres `server` não têm uma checagem própria; no Kubernetes isso é tarefa da sonda de prontidão. O `docker-compose.yml` de um servidor só não muda. As duas réplicas dividem o volume `tmp` para o `/tmp`, cada uma com os próprios arquivos, então ele pode ocupar o dobro. Aqui o login root do MinIO também é a chave do S3; use uma chave própria fora de um teste.

## Kubernetes

```sh
kubectl create secret generic mitoshi-env \
  --from-literal=MITOSHI_WEBHOOK_SECRET="$(...)" --from-literal=MITOSHI_CLIENT_SECRET="$(...)" \
  --from-literal=MITOSHI_SESSION_KEY="$(openssl rand -hex 32)" --from-literal=PGPASSWORD="$(...)"
kubectl create secret generic mitoshi-github-app --from-file=private-key.pem=./app-key.pem
helm install mitoshi deploy/helm/mitoshi -f my-values.yaml
```

### Várias réplicas

Um valor do chart faz as réplicas trabalharem como um servidor só:

```yaml
replicaCount: 2
ha:
  enabled: true                      # sets platform.mode ha, leader election and the bus
config:
  store: postgres://…                # required: the replicas share this database
podDisruptionBudget:
  enabled: true
```

Fora do Kubernetes, ponha você mesmo `platform.mode: ha` e `platform.bus.enabled: true` e um balanceador na frente. Ele não precisa manter cada pessoa na mesma réplica, e não pode segurar o `/api/stream`.

O que as réplicas dividem, e em quanto tempo:

| O quê | Como | Demora |
| --- | --- | --- |
| Logins, sessões, tokens de API | Postgres; um login pode começar em uma réplica e terminar em outra | nenhuma |
| Uma sessão revogada, uma saída no provedor | Postgres, e um aviso entre as réplicas | na hora; 5 segundos quando o aviso se perde |
| Uma permissão que o GitHub tirou | O webhook `member`, `membership` ou `repository`, em qualquer réplica, esvazia o cache de todas | na hora; 60 segundos sem o webhook ou o aviso |
| Uma transmissão ao vivo aberta quando a sessão dela acabou | Cada transmissão pergunta de novo | 15 segundos no máximo |
| Configurações e vínculos | Com versões no Postgres, e um aviso entre as réplicas | na hora; 30 segundos quando o aviso se perde |
| Execuções | Uma réplica consulta o GitHub e as escreve; as outras leem | menos de um segundo |
| Um webhook | A primeira réplica que recebe uma entrega registra o id dela no Postgres; a mesma entrega é `duplicate` em todas as outras | nenhuma |
| Eventos ao vivo | Cada réplica conta aos próprios leitores, depois de um aviso | menos de um segundo |

Quando o líder para ou morre, o Postgres libera a tarefa dele, e outra réplica a assume na próxima tentativa, em no máximo `platform.leader.retry_s` (5 segundos). Um líder que só perdeu a conexão com o banco percebe no mesmo tempo, então por esse momento dois podem consultar o GitHub; cada escrita é protegida pelo horário do GitHub, então uma execução nunca volta atrás.

`TestTwoReplicas` (`internal/server/replicas_test.go`) inicia dois processos do servidor sobre um Postgres e prova cada linha acima, mata o líder, traz uma réplica nova, corta a conexão do líder com o banco e para um deles em ordem; no fim, cada linha do registro de auditoria está no outro sistema, e cada corrente é conferida.

O que não é dividido: as medições que um job envia para `/api/ingest` aparecem ao vivo só para quem está na réplica que as recebeu; os outros as veem quando o job termina e o arquivo dele está no GitHub. Os limites de webhooks, de logins e de envios são contados por réplica.

### O job das migrações e as réplicas

Use `migrations.mode: verify` e `migrations.job.enabled: true` para rodar o `mitoshi migrate` como um job do Helm (`pre-install,pre-upgrade`) antes de cada publicação. Crie antes o Secret indicado em `migrations.job.secretName`, com o endereço do banco para o dono do esquema em `migrations.job.secretKey` (passado como `MITOSHI_STORE`); os pods ficam com o papel de execução e nunca mudam o esquema. O chart recusa `migrations.job.enabled` com qualquer modo que não seja `verify`. O pod do job tem os próprios rótulos, então a `NetworkPolicy` do servidor não vale para ele: permita a saída dele até o Postgres na política do seu cluster, se ela nega tudo por padrão.

O chart recusa `replicaCount` acima de 1 sem `ha.enabled: true`, um `config.store` com `postgres://` e um `config.extra` que não mexa em `platform.mode`. Com várias réplicas ele acrescenta regras para espalhar os pods (`topologySpread`, por nó e zona), a preferência por nós diferentes (`antiAffinity: soft|hard|none`, ignorada quando você define `affinity`) e, com `podDisruptionBudget.enabled`, um PodDisruptionBudget (`maxUnavailable: 1` é um valor válido).

### Encerramento, escala automática e saída para a rede

Com um SIGTERM, o servidor diz não em `/readyz` e ainda responde por 3 segundos, para que um balanceador mande o próximo pedido a outro lugar. Depois ele para de aceitar pedidos, encerra as transmissões ao vivo (uma página abre a dela de novo em outra réplica) e o que só lê, e dá a uma mudança já começada até 10 segundos para terminar. Assim ele para em até 13 segundos, e toda instalação tem de esperar mais que isso antes de matar o processo: o Compose tem `stop_grace_period: 30s`, e a unidade do systemd, `TimeoutStopSec=20s`. No chart, uma pausa `preStop` de `preStop.sleepSeconds` (no início 10, com a ação `sleep` do Kubernetes 1.30 ou mais novo; a imagem não tem um shell) deixa o endereço sair do Service antes do SIGTERM, e `terminationGracePeriodSeconds` (no início 30) cobre essa pausa, os 13 segundos e uma folga; o chart falha com menos que `preStop.sleepSeconds + 15`. Use `preStop.sleepSeconds: 0` para não ter a pausa.

`autoscaling.enabled: true` cria um HorizontalPodAutoscaler `autoscaling/v2` pelo uso de CPU e de memória (`targetCPUUtilizationPercentage`, `targetMemoryUtilizationPercentage`; 0 tira uma das medidas; `behavior` é repassado) e tira `spec.replicas` do Deployment, para o Helm não brigar com ele. Começa desligado e segue a mesma regra do `replicaCount`: um `minReplicas` ou `maxReplicas` acima de 1 precisa de `ha.enabled` e de um Postgres. As regras de espalhar os pods e o PodDisruptionBudget usam o maior dos dois limites. As duas medidas são uma parte do `resources.requests` do pod, então mantenha os pedidos definidos.

Com `networkPolicy.enabled`, três regras de saída opcionais abrem só o que um recurso precisa. Todas começam desligadas, e todas são recusadas quando ligadas sem destinos: `networkPolicy.s3` para o endereço de `platform.blobs`, `networkPolicy.ai` para os endereços de `ai.providers` e `networkPolicy.audit` para os sistemas que recebem o [envio da auditoria](GOVERNANCE.md#audit-stream) (no início na porta 6514). Elas aceitam `peers` (objetos NetworkPolicyPeer: um `ipBlock` para um endereço na nuvem, um `podSelector` ou `namespaceSelector` para o MinIO ou um servidor de modelos no cluster) e `ports` (no início 443). Uma NetworkPolicy compara endereços, e não nomes, então mantenha `ai.egress.allowed_hosts` como a lista do lado do servidor e ponha aqui as faixas de endereços do provedor. O Postgres tem a própria regra (`networkPolicy.postgres`). Cada chave é conferida pelo `values.schema.json`, então uma chave escrita errada faz o `helm lint` e o `helm template` falharem.

### Memória e espaço temporário

O pod pode usar 512Mi (`resources.limits.memory`), e `goMemLimit` põe `GOMEMLIMIT` em 384MiB para o servidor, três quartos disso. Mude os dois juntos: com um limite do programa perto do limite do pod, ou acima dele, o Kubernetes pode matar o servidor enquanto ele lê vários relatórios de testes grandes.

O `/tmp` do pod é um volume no disco do nó, limitado por `tmp.sizeLimit` (16Gi). O servidor abre ali os arquivos dos [relatórios de testes](guide/27-end-to-end-tests.md) enquanto os lê e guarda até 256 MB de capturas de tela e vídeos já abertos. Com o github.com ele usa no máximo 12Gi: oito arquivos sendo lidos, três sendo abertos por causa de uma captura de tela ou de um vídeo e um guardado, cada um de 1Gi. O Kubernetes derruba um pod que passa do limite, então mantenha `tmp.sizeLimit` acima disso.

### Ler o /metrics

No servidor do time, `GET /metrics` só responde a um token de API com o escopo `metrics` e sem limites de repositório, ou à sessão de um administrador (`internal/server/ops.go`); qualquer outra coisa recebe `401` e uma linha `authz.metrics` na auditoria. Um token com o escopo `ingest` também é aceito, para servidores configurados antes de `metrics` existir, mas ele também consegue escrever medições: prefira `metrics`.

Dê ao sistema de monitoramento uma conta própria em **Settings, Access, Service accounts**: nome `monitoring`, papel `viewer` e um token com o escopo `metrics` ([AUTH.md](AUTH.md#service-accounts)). O segredo aparece uma vez. Ele vence depois de 90 dias, se você não escolher outro prazo, então ponha a data no calendário do time. Guarde-o em um Secret e cite-o na configuração da coleta:

```yaml
scrape_configs:
  - job_name: mitoshi
    scheme: https
    metrics_path: /metrics
    authorization:
      type: Bearer
      credentials_file: /etc/prometheus/secrets/mitoshi-metrics-token
    static_configs:
      - targets: ["mitoshi.example.org"]
```

Com o Prometheus Operator, o chart consegue criar um `ServiceMonitor`, desligado no início. Crie antes o Secret e depois ligue:

```sh
kubectl create secret generic mitoshi-metrics --from-literal=token="$METRICS_TOKEN"
helm upgrade mitoshi deploy/helm/mitoshi -f my-values.yaml \
  --set metrics.serviceMonitor.enabled=true
```

`metrics.serviceMonitor.tokenSecret.name` e `.key` dizem o nome do Secret (no início `mitoshi-metrics`, chave `token`); `interval`, `scrapeTimeout`, `labels` (para um Prometheus que escolhe os monitores por rótulo) e `namespace` também são valores. Na sua máquina, o `/metrics` é aberto, só no endereço local.

### Checagens do chart e do blueprint

Rodadas pela última vez na branch que acrescentou o job das migrações, com `docker run --rm alpine/helm` (sem precisar instalar o Helm): `helm lint` passa com os valores do início e com um arquivo de valores para alta disponibilidade (3 réplicas, `ha.*`, modo verify com o job); `helm template` dos dois cria objetos válidos (`kubeconform -strict`: 10 recursos, 0 inválidos); as travas falham com as mensagens delas para `replicaCount=2` no modo de uma réplica, para `platform.mode: single` em `config.extra` com duas réplicas, para alta disponibilidade sem Postgres e para o job fora do modo `verify`. O `render.yaml` passa no esquema JSON publicado pelo Render (`https://render.com/schema/render.yaml.json`, `check-jsonschema`); ele ainda não foi instalado. A mudança do encerramento, da escala automática e da saída foi conferida do mesmo jeito com os valores do início, os de alta disponibilidade e os do HPA (`helm lint`, `helm template`, as falhas das travas para a escala acima de 1 sem `ha.enabled`, uma regra de saída ligada sem destinos, um prazo de encerramento curto e uma chave escrita errada) e com `docker compose config` nos dois arquivos do compose; nada foi instalado nem iniciado. Repita isso na sua máquina antes de mudar o chart; os workflows do CI continuam manuais.

O chart só cita os segredos pelo nome; ele nunca escreve um valor. O pod roda sem root, com o sistema de arquivos raiz só para leitura, sem nenhuma capability e com o perfil seccomp `RuntimeDefault`. A `NetworkPolicy` (ligada no início) permite a entrada na 7788, o DNS, o Postgres e o HTTPS até o GitHub; ponha em `networkPolicy.githubCIDRs` as faixas de `https://api.github.com/meta` para uma lista fechada, senão ela permite a 443 para qualquer endereço público. O Ingress começa desligado; ligue-o e defina `ingress.host`, `ingress.className` e um Secret com o TLS.

## Render

O blueprint `render.yaml`, na raiz do repositório, monta o `deploy/Dockerfile` e cria um banco Postgres. Ele só define os segredos como nomes de variáveis de ambiente: preencha `MITOSHI_WEBHOOK_SECRET` e `MITOSHI_CLIENT_SECRET` no painel do Render; `MITOSHI_SESSION_KEY` é gerado, e `PGPASSWORD` vem do banco.

1. Crie o blueprint pelo botão "Deploy to Render" do README.
2. No serviço, acrescente dois Secret Files: `config.json` (a configuração de `deploy/config/server.example.json` com o seu `public_url`, os ids do App e o endereço interno do banco que o Render mostra, `sslmode=require`) e `github-app.pem`. Ponha `/etc/secrets/github-app.pem` em `private_key_file`.
3. Publique de novo e depois registre o GitHub App com o endereço do serviço como `public_url`.

O blueprint segue o formato que o Render documenta, e as pessoas que mantêm o projeto ainda não o instalaram.

## Registrar o GitHub App

`deploy/github-app/manifest.json` é o manifesto do App. As permissões dele são só de leitura; qualquer recurso que escreve no GitHub (um check com as medições do sampler, um comentário em um pull request) é uma permissão à parte, que você liga e que está desligada no manifesto. As ações do painel (rodar de novo, cancelar, iniciar, aprovar, fazer merge) são uma delas: deixe `github.actions.write` como false se você não for dar também as permissões abaixo. Revise a lista de permissões do manifesto antes de enviá-lo.

É o mesmo App que a página da primeira configuração cria. Ele lê Actions, Checks, Contents, Members, Metadata e Pull requests e recebe `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` e `membership`. [Os direitos do App](guide/06-team-server.md#the-rights-of-the-app) diz para que serve cada um e o que para de funcionar sem ele. Um App registrado antes mantém a lista antiga: acrescente o que falta no GitHub, nas configurações do App, em **Permissions & events**.

1. Troque os endereços de exemplo em uma cópia do manifesto pelo seu `public_url`.
2. Abra `https://github.com/settings/apps/new?state=<random>` (ou o equivalente da organização) e envie o manifesto, ou copie os campos dele no formulário.
3. Gere uma chave privada, guarde-a como o segredo `github-app.pem` de cima e ponha `app_id` e `client_id` na configuração.
4. Ponha `<public_url>/api/webhook` como endereço do webhook, com um segredo aleatório e longo; exporte-o na variável indicada em `webhook_secret_env`. O manifesto já traz os eventos. Em um formulário que você preenche à mão, marque os direitos acima e inscreva o App em `workflow_run`, `workflow_job`, `check_run`, `pull_request`, `pull_request_review`, `push`, `member`, `repository` e `membership`. Os seis primeiros atualizam as páginas abertas e são a fonte principal do estado das execuções: um repositório com uma entrega nos últimos 15 minutos deixa de ser consultado e só é conferido a cada 10 minutos. Os três últimos tiram na hora o acesso de quem o perdeu. Sem eventos, o servidor consulta o GitHub com ETag e espaça as consultas quando nada acontece. **Integrations** mostra, por repositório, se ele é alimentado por webhook ou por consultas, a última entrega e, por hora, as chamadas cobradas, as leituras condicionais, que são de graça, e o que veio do armazenamento.
5. Instale o App na organização e anote o id da instalação (`installation_id`).

### Se você quiser: agir no GitHub pelo painel

Ponha `true` em `github.actions.write` na configuração do servidor e aumente as permissões do App em uma cópia do manifesto, nunca em `deploy/github-app/manifest.json`:

```json
"default_permissions": {
  "actions": "write",
  "checks": "read",
  "contents": "write",
  "members": "read",
  "metadata": "read",
  "pull_requests": "write"
}
```

Instale o App só em repositórios escolhidos, nunca em todos os da organização. `contents: write` deixa o token do App fazer push em qualquer repositório em que ele está instalado, então um token vazado ou usado para o mal alcança todos eles, mesmo que o painel nunca chame um endereço de conteúdo. Como o painel age com o token da própria pessoa conectada, o GitHub também limita cada ação ao que essa pessoa pode fazer. Aprovar é uma chave à parte (`github.actions.approve`, desligada no início), porque uma aprovação pode cumprir a proteção de uma branch.

`actions: write` serve para rodar de novo, cancelar e iniciar; `pull_requests: write` e `contents: write`, para aprovar e fazer merge. Quem é dono da organização aprova as permissões novas na instalação. Sem elas o GitHub responde 403, e o painel diz qual permissão falta. Só os papéis `maintainer` e `admin` (ação `act_github`) conseguem usar os botões, e cada uso entra na auditoria.

## Um GitHub App próprio para o `serve`

O `serve` pode usar um GitHub App só dele em vez do seu token pessoal do `gh`, então o limite é dele e não é dividido com cada outra chamada que o `gh` ou um agente seu faz.

```sh
mitoshi app create [--org my-org] [--web-url https://github.example.com] [--no-open]
```

`--org` cria o App em uma organização, `--web-url` aponta para um GitHub Enterprise Server, e `--no-open` imprime o endereço em vez de abrir o navegador.

1. O comando escuta em `127.0.0.1`, em uma porta aleatória, e abre o navegador em uma página que diz o que o App pede: Actions, Checks, Contents, Metadata e Pull requests, todos só para leitura, e nenhum webhook. [Os direitos do App](guide/06-team-server.md#the-rights-of-the-app) diz o que para de funcionar sem um deles. **Continue to GitHub** envia para lá o manifesto do App. Use `--no-open` para imprimir o endereço.
2. Você aprova o App no GitHub. O GitHub volta para o endereço local com um código de uso único; o comando confere o estado, troca o código e guarda o id e a chave privada do App em `$XDG_STATE_HOME/mitoshi` (no início `~/.local/state/mitoshi`) como `app.json` e `app.pem`, os dois com o modo 0600. A chave nunca é impressa nem escrita em um log, e o `serve` recusa um arquivo de chave que o grupo ou outras pessoas conseguem ler.
3. Instale o App em cada organização ou conta que você segue (o comando imprime o link da instalação). O comando desiste depois de 10 minutos; `--force` troca um App já guardado.

Um App criado antes de ele pedir Contents desenha os pipelines sem linhas entre os jobs. Acrescente **Contents**, só leitura, no GitHub, nas configurações do App, em **Permissions & events**, e aceite a mudança onde o App está instalado.

Daí em diante o `mitoshi serve` cria um token de instalação por dono, guarda-o até 5 minutos antes de ele vencer e o usa em todos os repositórios de um dono em que o App está instalado. Os donos sem o App continuam com o seu token do `gh`, então os dois convivem. Só com o App guardado e sem um token do `gh`, `serve --repo` ainda funciona para os donos em que ele está instalado. **Integrations** (`/api/integrations`) lista, para cada repositório, a identidade em uso (`app` ou `token`) e o que resta do limite dela. As consultas GraphQL e as de `/user` continuam com o token do `gh`.

O servidor do time continua usando `github.app_id`, `private_key_file` e `installation_id` da configuração dele; os repositórios dele aparecem com a identidade `app` na mesma tela.

## Webhooks para o `serve` na sua máquina

Um `serve` na sua máquina não tem um endereço público, então o GitHub não consegue chamá-lo. Sem um webhook ele consulta o GitHub (depressa só enquanto uma execução anda, com espaços maiores quando nada acontece, e parado perto do limite). Para receber as mudanças na hora, repasse as entregas do GitHub com a extensão do GitHub CLI:

```sh
gh extension install cli/gh-webhook
export MITOSHI_WEBHOOK_SECRET="$(openssl rand -hex 24)"
mitoshi serve --repo owner/name
gh webhook forward --repo=owner/name --events=workflow_run,workflow_job,check_run,pull_request,pull_request_review,push \
  --url=http://127.0.0.1:7788/api/webhook --secret="$MITOSHI_WEBHOOK_SECRET"
```

Defina a variável antes do `mitoshi serve` (pelo menos 16 bytes), senão o endereço responde `404`. As entregas são assinadas com esse segredo e conferidas como as de um servidor do time. Um repassador no estilo do smee, que envia o corpo sem mudanças e os cabeçalhos `X-Hub-Signature-256`, `X-GitHub-Event` e `X-GitHub-Delivery`, funciona do mesmo jeito. O repasse só dura enquanto o comando roda; quando ele para, o repositório volta às consultas depois de 15 minutos. Um `serve` que só lê quando alguém pede também aceita as entregas: as páginas abertas de execuções e de pull requests andam sozinhas, sem um pedido ao GitHub pelo que uma entrega diz.

## GitHub Enterprise Server

- Ponha `https://<ghes-host>/api/v3` em `github.api_url`. Para uma empresa no GHE.com é `https://api.<name>.ghe.com`.
- Deixe `oidc.issuer` de fora. O servidor usa então quem assina os tokens dos jobs naquele GitHub: `https://<ghes-host>/_services/token`, ou `https://token.actions.<name>.ghe.com`. Ele se recusa a iniciar com o emissor do github.com ao lado de outro GitHub, porque um job de qualquer pessoa no github.com poderia enviar medições para um repositório de mesmo nome. Mantenha `oidc.audience` igual à entrada `audience` da action do sampler (no início `mitoshi`).
- Registre o App na instância do GHES, e não no github.com. O servidor precisa alcançar o endereço do GHES em vez de `api.github.com`: mude `networkPolicy.githubCIDRs` de acordo.
- Uma versão do GHES mais velha que a que trouxe o OIDC para o Actions não consegue usar o envio das medições com OIDC; use `checkrun`.
- Um Enterprise Server não conta pedidos até que o administrador dele defina um limite. O painel diz então **No limit** onde mostra um número com o github.com, e `github.budget_percent` não tem efeito. O `mitoshi serve` continua lendo os repositórios que encontrou devagar o bastante para `--api-budget`.
- Os comandos `serve`, `watch`, `tui`, `analyze`, `mcp` e `doctor` recebem o mesmo endereço com `--api-url`. Em um job eles já o conhecem. Eles pedem ao `gh` CLI o token daquele GitHub e de nenhum outro, então entre ali uma vez: `gh auth login --hostname <ghes-host>`.
- As pessoas e as organizações aparecem com as iniciais no lugar de uma foto. O Mitoshi só pede fotos ao github.com quando trabalha com o github.com, então nenhum nome sai da sua rede.
- A versão 3.19, a mais velha que o GitHub ainda mantém, tem tudo o que o Mitoshi pede, com uma exceção: ela não diz quanto um repositório pode guardar em caches. A página **Caches** conta então com 10 GB e diz que é o limite usual. Isso foi comparado em 2026-12-23 com a descrição que o GitHub publica da API REST e GraphQL dessa versão, e não com um servidor no ar.

### O que os seus workflows precisam ali

Os exemplos destes guias foram escritos para o github.com. Em um Enterprise Server faltam algumas das coisas que eles citam, ou elas são mais velhas:

| Em um workflow | Em um Enterprise Server |
| --- | --- |
| `runs-on: ubuntu-latest` | O GitHub não oferece máquinas para ele. Ponha o rótulo dos seus próprios runners |
| `versatile-sh/mitoshi/action` | O servidor precisa ter este repositório, e `actions/cache`, `actions/setup-go` e `actions/upload-artifact` nos commits que `action/action.yml` indica. O runner busca todas elas antes do primeiro passo de um job, também as que o job não usa, e o job para quando falta uma. Sem o GitHub Connect, copie-as com o [`actions-sync`](https://github.com/actions/actions-sync), ou [fique sem a action](guide/04-sampler-action.md#without-the-action) |
| O envio `none` da action | Ele entrega as medições em um artefato, e a versão de `actions/upload-artifact` que está na action não funciona ali. O envio do artefato falha, o job continua, e o Mitoshi não mostra medições. Use `otlp` ou `checkrun`: com eles as medições chegam enquanto o job roda, sem um artefato |
| `version` da action | O programa vem do github.com. Sem um caminho até lá, ponha-o na imagem dos seus runners e deixe `version` de fora: então nada é baixado |
| `setup-go: "true"`, `actions/setup-go` e `go install` | O Go vem do cache de ferramentas do runner, senão do github.com ou de go.dev, e os módulos vêm do `GOPROXY` |
| `job.check_run_id` | Vazio com um servidor ou um runner mais velho. O sampler procura então o job dele pelo nome do runner, o que precisa de `actions: read` em `permissions` |
| `actions/upload-artifact@v4` | Escreva `actions/upload-artifact@v3.2.2`. O Mitoshi lê os relatórios de testes dos dois |
| `actions/download-artifact@v4` | Escreva `actions/download-artifact@v3` |

A action `actions/checkout` já vem com o servidor.

## Sem acesso à internet

O Mitoshi roda em uma rede fechada para a internet. Ele não pergunta a ninguém por uma licença nem por uma versão mais nova, não informa nada sobre o uso, e o painel traz os próprios scripts, estilos e fontes. `TestAServerInAClosedNetworkAsksOnlyWhomItsConfigurationNames` (`internal/server/closed_network_test.go`) prova isso: um servidor atrás de um proxy que anota cada endereço recebe um login, um webhook, as medições de um job e um pedido de cada página, e só fala com o GitHub, o provedor de login e o envio da auditoria da configuração dele.

O que o servidor precisa alcançar:

| Endereço | Quando |
| --- | --- |
| O endereço de `github.api_url` | Sempre |
| Com o github.com também `github.com` | Login com o GitHub |
| Com o github.com também `token.actions.githubusercontent.com` | As chaves dos tokens com que os jobs enviam as medições (envio `otlp`) |
| Com o github.com também `*.blob.core.windows.net` e `*.actions.githubusercontent.com` | Logs, relatórios e artefatos: o GitHub responde com um endereço ali. Um Enterprise Server pode responder com um endereço do armazenamento que o administrador dele deu ao Actions |
| O seu Postgres | Com dados em `postgres://` |
| O emissor de um provedor de login e os endereços que ele indica | Login com esse provedor |
| O que você configurou em `audit.streams`, `platform.blobs.s3` e `ai.providers`, e os canais e as exportações do `mitoshi.yaml` | Só o que você configurou |

### O que levar para dentro

| Para | Leve | Prova do outro lado |
| --- | --- | --- |
| O servidor | A imagem, pelo hash dela. Com o job de backup também a imagem oficial `postgres` | O seu registro mostra o hash que você conferiu |
| A instalação | A tag como um único arquivo do Git. Ela traz o chart, os arquivos do Compose, a action e estas páginas em `docs/` | O commit é o que você revisou |
| Runners, e pessoas que usam os comandos | O arquivo compactado do programa, `checksums.txt`, `mitoshi_<version>_provenance.sigstore.json` e `trusted_root.jsonl`. Para a conferência também o `gh` CLI | `gh attestation verify` e `sha256sum` |
| Workflows com a action, em um Enterprise Server | Os repositórios que [os seus workflows precisam](#what-your-workflows-need-there) | Um workflow indica um commit, e o commit identifica o conteúdo |

Em uma máquina com internet, [confira a versão](VERIFY.md) e fique na pasta que essa página cria. Ela tem os arquivos da versão. Acrescente os outros três:

```bash
git -C .. bundle create "$PWD/mitoshi.bundle" "$tag"
gh attestation trusted-root > trusted_root.jsonl
skopeo copy --all --preserve-digests "docker://$subject" dir:image
printf '%s\n' "$commit" "$digest"
```

Leve a pasta para dentro. Anote o commit e o hash e leve-os por outro caminho. Na rede fechada, na mesma pasta:

```bash
VERSION=1.2.3
git clone --branch "v$VERSION" mitoshi.bundle mitoshi
commit=$(git -C mitoshi rev-parse HEAD)
gh attestation verify checksums.txt --hostname github.com -R versatile-sh/mitoshi \
  --signer-workflow versatile-sh/mitoshi/.github/workflows/release.yml \
  --source-ref "refs/tags/v$VERSION" --source-digest "$commit" \
  --bundle "mitoshi_${VERSION}_provenance.sigstore.json" --custom-trusted-root trusted_root.jsonl
sha256sum --check --strict checksums.txt
skopeo copy --all --preserve-digests dir:image "docker://registry.example.com/mitoshi:$VERSION"
printf '%s\n' "$commit" "$(skopeo inspect --format '{{.Digest}}' "docker://registry.example.com/mitoshi:$VERSION")"
```

O último comando mostra os dois de novo, e eles têm de ser os que você anotou. `trusted_root.jsonl` traz as chaves públicas por trás das assinaturas. Busque-o de novo a cada versão, porque essas chaves mudam; sem internet, uma chave cancelada depois disso não é percebida. O GitHub explica [essa conferência](https://docs.github.com/en/actions/how-tos/secure-your-work/use-artifact-attestations/verify-attestations-offline).

### Imagens do seu próprio registro

O pod roda exatamente a imagem que você conferiu quando os valores indicam o hash dela. O chart está em `deploy/helm/mitoshi` da tag e não precisa de outro chart.

```yaml
image:
  repository: registry.example.com/mitoshi
  digest: "sha256:<the digest that you verified>"
imagePullSecrets:
  - name: registry-example
backup:
  image:
    repository: registry.example.com/postgres
```

A imagem oficial `postgres` do job de backup é a única outra imagem do chart. O Compose lê as imagens dele do `.env`: `MITOSHI_IMAGE` e `MITOSHI_POSTGRES_IMAGE`, e no exemplo com alta disponibilidade `MITOSHI_MINIO_IMAGE`, `MITOSHI_MINIO_CLIENT_IMAGE` e `MITOSHI_NGINX_IMAGE`.

### Certificados da sua própria autoridade

O servidor confia nas autoridades da imagem, ou nas da máquina quando roda sem uma. Muitas empresas assinam elas mesmas os certificados do GitHub, do provedor de login ou do proxy delas. Dê também essa autoridade ao servidor, ao lado das outras:

```sh
kubectl create configmap company-ca --from-file=ca.crt=./company-ca.pem
helm upgrade mitoshi deploy/helm/mitoshi -f my-values.yaml --set trustedCA.configMap=company-ca
```

O servidor e o job das migrações a usam em cada conexão. O job de backup encontra o arquivo em `/etc/mitoshi-ca/ca.crt`: indique-o como `sslrootcert` no endereço do banco do backup. Sem o Kubernetes, aponte `SSL_CERT_FILE` para o arquivo. Reinicie o servidor depois de uma mudança. Um envio da auditoria pode ter uma autoridade própria ([Envio da auditoria](GOVERNANCE.md#audit-stream)).

### Através de um proxy

O servidor lê `HTTPS_PROXY`, `HTTP_PROXY` e `NO_PROXY` do ambiente dele (`extraEnv` no chart), para cada conexão, menos o Postgres e o syslog. Ponha os endereços da sua própria rede em `NO_PROXY`. Um proxy que abre o TLS precisa que a autoridade dele esteja na lista acima.

O chart só deixa o servidor sair para endereços públicos na porta 443. Um proxy, e tudo o que tem um endereço privado, precisa de uma regra: `networkPolicy.githubCIDRs` para o GitHub, `s3`, `ai` e `audit` ao lado dela para esses sistemas, e `networkPolicy.extraEgress` para o resto.

### Runners sem acesso à internet

Ponha o programa `mitoshi` na imagem dos seus runners e o chame no workflow, sem a action: veja [Sem a action](guide/04-sampler-action.md#without-the-action). A action também não baixa nada quando encontra o `mitoshi` no `PATH` e está sem `version`.

### Confira

```sh
kubectl exec deploy/mitoshi-mitoshi -- /mitoshi auth check --config /etc/mitoshi/config.json
```

Ele abre o endereço de cada provedor de login e as chaves dos tokens dos jobs a partir de onde o servidor roda, e diz o que consertar.

### Prove que ele não fala com mais ninguém

1. Deixe o servidor sair por um proxy que anota cada endereço, use o painel por um dia e compare a lista com [o que o servidor precisa alcançar](#without-internet-access). O Postgres e um envio por syslog não passam pelo proxy; os dois estão na sua configuração.
2. Feche todas as outras saídas, com `networkPolicy` do chart ou com o seu firewall. Tudo tem de continuar como antes.
3. Olhe a política que vem com cada página. Ela só deixa o navegador carregar scripts, fontes e dados deste servidor, e fotos do github.com só quando o Mitoshi trabalha com o github.com:

```sh
curl -sI https://mitoshi.example.com/ | grep -i content-security-policy
```

4. Rode o teste citado acima, no código da sua versão. Ele precisa do Go e de um Postgres vazio:

```sh
MITOSHI_TEST_POSTGRES_DSN="$DSN" go test -count=1 -run TestAServerInAClosedNetworkAsksOnlyWhomItsConfigurationNames ./internal/server
```

### Endereços que ficam sem uso

O programa e as páginas dele trazem estes endereços da internet. Em uma rede fechada, com um GitHub próprio, ninguém os chama, a não ser que você configure o que a segunda coluna diz. `TestEveryOutsideAddressIsInTheGuide` (`internal/repohygiene/outside_test.go`) mantém a lista completa.

| Endereço | Quem o chamaria, e quando |
| --- | --- |
| `api.github.com` | O servidor e os comandos, sem outro endereço da API |
| `github.com` | O servidor para o login com o GitHub e o navegador para fotos, os dois só quando o Mitoshi trabalha com o github.com. Uma pessoa que segue um link para estas páginas |
| `token.actions.githubusercontent.com` | O servidor para as chaves dos tokens dos jobs, quando ele trabalha com o github.com |
| `avatars.githubusercontent.com` | O navegador para fotos, quando o Mitoshi trabalha com o github.com |
| `login.microsoftonline.com`, `accounts.google.com`, `oauth.id.jumpcloud.com`, `gitlab.com`, `cognito-idp.<region>.amazonaws.com` | O servidor e o navegador, com um provedor de login desse tipo |
| `api.anthropic.com` | O servidor, com um provedor do tipo `anthropic` em `ai.providers` |
| `events.pagerduty.com`, `api.opsgenie.com` | O servidor, com um canal desse tipo |
| `s3.<region>.amazonaws.com`, `sts.<region>.amazonaws.com` | O servidor, com `platform.blobs.s3` e sem outro endereço ali. O segundo dá o acesso quando o servidor roda com um papel da AWS |
| `169.254.169.254` | O servidor, com `platform.blobs.s3` e sem uma chave própria. Este endereço fica dentro de uma máquina de nuvem e dá o acesso; ele não está na internet |
| `docs.github.com`, `cli.github.com`, `docs.slack.dev`, `www.githubstatus.com`, `dequeuniversity.com` | Uma pessoa que segue um link ou uma dica |
| `mitoshi.versatile.sh`, `raw.githubusercontent.com` | Uma pessoa ou um agente de IA que roda o comando de instalação do guia de preparação |
| `adaptivecards.io`, `schemas.openid.net`, `www.w3.org` | Ninguém. São nomes de formatos que parecem endereços |

As imagens do chart e do Compose vêm de `ghcr.io` e do Docker Hub até que você [indique o seu próprio registro](#images-from-your-own-registry).

### O que é diferente ali

| Parte | Em uma rede fechada |
| --- | --- |
| Fotos | As pessoas e as organizações aparecem com as iniciais |
| Estas páginas | Os guias estão dentro do painel: abra a conta no pé do menu e escolha **Documentation**. Os links para as outras páginas levam ao github.com; leia essas na pasta `docs/` que você levou para dentro |
| Instalação na máquina de uma pessoa | O comando e o texto para um agente de IA no guia de preparação buscam na internet. Dê às pessoas o arquivo compactado que você levou para dentro |
| Assistente | Ele diz que não está configurado até que `ai.providers` indique um servidor de modelos. Um dentro da sua rede basta ([Assistente de IA](guide/18-ai-assistant.md)) |
| Mensagens | Não há nenhuma até que você configure um destino. Quando o endereço dele não pode ser alcançado, a página **Alerting** diz em **Lately**, para cada mensagem, que ela falhou e por quê |
| Medições dos jobs | Quando o servidor não consegue ler as chaves do seu GitHub ele responde 503, o sampler envia as mesmas medições de novo, e o registro de auditoria diz que as chaves não puderam ser lidas |

## TLS

Termine o TLS na frente (Ingress, Caddy, nginx) e ponha o proxy em `trusted_proxies`, ou defina `tls_cert` e `tls_key`. As sessões e os tokens do sampler nunca podem passar por HTTP simples. Os webhooks precisam de HTTPS do lado do GitHub quando o endereço é público.

## Backup e restauração

<!-- description: O que guardar de um servidor do time, os comandos mitoshi backup e restore, com que frequência, e um treino por trimestre. -->

Este é o passo a passo. Os dados vêm do GitHub, então uma perda total custa o histórico, as tendências, a auditoria, os vínculos de acesso, as configurações, os quadros que as pessoas montaram e as decisões de quarentena, e não o código nem os logs do CI. A auditoria e o estado dos acessos não existem em nenhum outro lugar, e por isso têm um backup como o de um banco principal.

### O que guardar

| O quê | Onde fica | Como |
| --- | --- | --- |
| O banco, com `audit` e a âncora `audit_head`, as execuções, as configurações e os vínculos (`settings_versions`), os quadros que todos veem (`shared_dashboards`) e os de cada pessoa (`user_preferences`), a quarentena, as sessões e a lista de migrações | Postgres | `mitoshi backup` (abaixo), ou a recuperação a um ponto no tempo do seu provedor |
| Os arquivos grandes: os logs guardados dos jobs | `platform.blobs.file.dir`, ou o bucket S3 | `mitoshi backup` copia uma pasta `file`; proteja um bucket S3 com versões e uma cópia em outra região, e restaure a partir dali |
| A configuração do servidor (`config.json` ou o `values.yaml` do Helm) | O seu repositório, ConfigMap ou cofre | Guarde-a no controle de versão; ela tem nomes de segredos, nunca os valores |
| Os segredos | O seu cofre de segredos | Nunca em uma pasta de backup: a chave de sessão, `platform.session_key_previous_env`, a chave privada do GitHub App, os segredos do webhook e do cliente do App, as chaves do S3 e as dos provedores de IA |

A chave de sessão (`session_key_env`) fecha o token do GitHub de cada sessão e de cada token de API pessoal, o estado de um login em andamento e os códigos do login por dispositivo (AES-256-GCM, com a chave derivada por HKDF; veja [AUTH.md](AUTH.md)), e assina o cookie da sessão. Perdê-la encerra todas as sessões e todos os tokens de API pessoais: as pessoas entram de novo e refazem os tokens delas, e a linha de comando precisa de `mitoshi login` outra vez. Nada mais é cifrado com ela, então as execuções, as linhas de auditoria e as configurações continuam legíveis. Se você restaurar com uma chave de sessão nova, conte com isso; com a antiga em `session_key_previous_env`, as linhas fechadas continuam legíveis. A chave privada do GitHub App e os segredos podem ser gerados de novo nas configurações do App, ao custo de registrar outra vez a chave e o segredo do webhook.

### Papéis do banco

`pg_dump` e `pg_restore` rodam com papéis próprios, e não com o do aplicativo. Todas as tabelas exigem a segurança por linha, então um papel sem `BYPASSRLS` recebe "query would be affected by row-level security policy" do `pg_dump`, e o `mitoshi backup` diz isso.

```sql
CREATE ROLE mitoshi_backup LOGIN BYPASSRLS PASSWORD '<from your secret store>';
GRANT pg_read_all_data TO mitoshi_backup;
```

A restauração roda o `pg_restore` como superusuário ou com o papel de administração do provedor (ele precisa de `BYPASSRLS`, de `CREATEROLE` e do direito de trocar o dono dos objetos; o treino abaixo prova que o seu papel tem isso) e depois aplica as migrações e confere a corrente da auditoria como dono do esquema. Os programas (`pg_dump`, `pg_restore`) têm de estar no `PATH` e ser pelo menos da versão principal do servidor. A imagem é distroless e não os traz, então rode os comandos em um job ou em uma máquina que os tenha; o CronJob do Helm, abaixo, usa a imagem `postgres`.

### Fazer um backup

```sh
mitoshi backup --config server.json --out /backups/mitoshi-$(date -u +%Y%m%dT%H%M%SZ)
```

Ou sem uma configuração: `MITOSHI_STORE=postgres://mitoshi_backup:...@db/mitoshi?sslmode=verify-full mitoshi backup --out DIR --blobs /var/lib/mitoshi/blobs`. Com `--config`, o banco é o `store` da configuração, então aponte-o para o papel de backup em uma cópia dela ou passe `--store`.

A pasta tem o `db.dump` (formato próprio do Postgres, uma foto coerente de todas as tabelas, então `audit` e `audit_head` sempre combinam), `blobs/` (uma cópia da pasta dos arquivos grandes, feita depois do dump, para que exista todo objeto que ele cita; os objetos escritos no meio-tempo são órfãos, que a limpeza tira depois de 24 horas) e o `manifest.json` (o formato, a hora, a versão do programa, as versões do esquema no dump e o SHA-256 dele). O comando escreve o manifesto por último e recusa uma pasta que já tem um. Os dumps têm o modo `0600`; cifre a pasta no disco e copie-a para fora da máquina.

### Horário, RPO e RTO

- **Horário.** Pelo menos uma vez por dia; a cada hora, se perder um dia de linhas de auditoria não for aceitável. Guarde os diários pelo prazo da sua política de auditoria e pelo menos uma cópia onde a mesma falha não chega (outra conta, região ou provedor).
- **RPO**, quanto se pode perder, é o intervalo entre os backups. Para minutos em vez de horas, use o arquivamento do WAL ou a recuperação a um ponto no tempo do seu provedor para o banco, e mantenha o `mitoshi backup` para a cópia conferida pelo manifesto e testada na restauração. Uma restauração leva a corrente da auditoria de volta ao estado do backup: as linhas escritas depois somem, e a âncora em `audit_head` volta com elas. Cada corrente passa a dizer que foi restaurada, mas só uma cópia fora do banco sabe quais linhas sumiram: um [envio da auditoria](GOVERNANCE.md#audit-stream), ou pelo menos o último hash da corrente de cada dono (o campo `head` de `GET /api/admin/audit/verify`), anotado em um horário fixo. A restauração imprime o último hash que o backup tinha; compare-o com o seu.
- **RTO**, quanto se demora para voltar, é o tempo de criar um banco, rodar o `pg_restore`, aplicar as migrações, conferir a corrente e copiar os arquivos grandes. Ele cresce com o tamanho dos dois: meça no treino e anote o número. Um banco vazio volta em poucos segundos; não calcule a partir disso.
- **Retenção.** O servidor apaga as medições e as análises conforme `retention_days`; um backup tem o que existia na hora dele, então um backup velho ainda pode ter linhas que a retenção já apagou. Apague os backups em um prazo que combine com a sua política.

No Kubernetes, o chart consegue criar um CronJob que escreve um dump em um volume. Ele começa desligado (`backup.enabled: false`) e cobre só o banco:

```sh
kubectl create secret generic mitoshi-backup --from-literal=MITOSHI_BACKUP_STORE='postgres://mitoshi_backup:...@db/mitoshi?sslmode=verify-full'
helm upgrade --install mitoshi ./deploy/helm/mitoshi -f my-values.yaml \
  --set backup.enabled=true --set backup.persistence.existingClaim=mitoshi-backups
```

Ele roda o `pg_dump` na imagem `postgres`, confere o arquivo com `pg_restore --list`, dá a ele o nome final e apaga os dumps mais velhos que `backup.keepDays`. O dump fica no volume pedido: ponha-o em um disco que sobrevive ao cluster ou copie-o para fora, e acrescente os arquivos grandes e o manifesto com o `mitoshi backup`, a partir de um job que tenha os programas. Restaure um dump do CronJob com `mitoshi restore --from <the file>`, como descrito abaixo.

### Restaurar

1. **Pare quem escreve.** Leve o servidor a zero réplicas (`kubectl scale deployment/mitoshi --replicas=0`) ou pare o serviço. Uma restauração é feita em um banco vazio; para trocar um que está no ar, restaure ao lado dele e mude o endereço.
2. **Crie o banco.** `CREATE DATABASE mitoshi_restored OWNER mitoshi_owner;` O papel dono e o `mitoshi_app` já existem quando o cluster é o mesmo; em um cluster novo, crie `mitoshi_owner` como em [Postgres](#postgres) (o `mitoshi_app` é criado para você se faltar).
3. **Restaure.**

```sh
MITOSHI_RESTORE_ADMIN_STORE='postgres://admin:...@db/mitoshi_restored?sslmode=verify-full' \
MITOSHI_STORE='postgres://mitoshi_owner:...@db/mitoshi_restored?sslmode=verify-full' \
  mitoshi restore --from /backups/mitoshi-20261219T021700Z --blobs /var/lib/mitoshi/blobs
```

O `restore` diz primeiro o que vai fazer: qual banco volta para qual hora, se isso apaga o que está lá, e o que acontece com as sessões e os tokens de API. Nenhuma opção tira esse texto, e quando ele não pode ser escrito nada é mudado. Depois ele confere o dump com o hash do manifesto, lê as versões do esquema gravadas nele e recusa um dump com uma migração que este programa não conhece (uma versão mais nova o escreveu: rode a mesma ou uma mais nova). Ele restaura em uma transação só (qualquer erro deixa o destino vazio), aplica as migrações que este programa traz e que faltam no dump, [encerra o acesso que não pode voltar](#what-comes-back-with-a-backup), conta as linhas, percorre cada corrente de auditoria até a âncora dela e copia os arquivos grandes. Ele termina com um erro em qualquer falha, também com uma corrente quebrada ou uma que ele não consegue ver inteira. Quando isso acontece depois que os dados voltaram, ele diz que nenhum servidor pode iniciar sobre esse banco, e `mitoshi restore --in-place` retoma o trabalho quando a causa some. No fim ele imprime o esquema, as migrações que aplicou, o número de linhas, o tamanho de cada corrente de auditoria com o último hash no backup e o de agora, o número de arquivos grandes e o que falta você fazer. `--clean` apaga antes os objetos que existem, em vez de recusar um banco que não está vazio. `--from` também aceita um dump sozinho, como o do CronJob; não há um manifesto ao lado dele, então o hash dele não é conferido.
4. **Aponte o servidor para ele.** Os mesmos segredos (a chave de sessão acima de tudo), a mesma configuração, e `store` com o banco restaurado. Inicie uma réplica e confira `GET /readyz`, e depois `GET /api/admin/audit/verify` como administrador: `"ok": true` para cada dono.
5. **Faça os passos que o comando imprimiu** antes de deixar as pessoas entrarem. O primeiro é comparar o último hash de cada corrente no backup com o que você anotou fora do banco. Registre o intervalo entre o backup e o incidente. As execuções que terminaram nesse intervalo voltam quando o GitHub as envia de novo ou quando as consultas as alcançam, dentro do prazo do próprio GitHub; repita as entregas de webhook perdidas na página "Recent deliveries" do App.
6. **Volte ao número de réplicas** e registre o incidente, o backup usado e o tempo medido.

### O que volta com um backup

Um backup tem o acesso da hora dele, então quem o perdeu depois o teria de novo. O `restore` encerra o que pode encerrar sem saber mais, e imprime o resto como passos para você. Se o banco que você substitui ainda responde, restaure em um banco novo em vez de usar `--clean`, e guarde o antigo até terminar os passos: a auditoria dele diz o que foi tirado depois.

| O quê | Depois de uma restauração |
| --- | --- |
| Sessões, logins em andamento, agentes conectados | Encerrados, então todos entram mais uma vez. `--keep-sessions` mantém as sessões: só para uma mudança planejada, com o servidor parado antes do backup |
| Tokens de API | Voltam a funcionar, também um que foi revogado depois do backup. O comando diz o nome e o dono de cada um. Revogue um na página Access, ou todos com `--revoke-tokens`. Quais foram revogados depois está na cópia da auditoria fora do banco, como `token.revoke` |
| Pessoas do diretório (SCIM) | Como estavam, também quem foi desativado depois. O provedor de identidade recusa o login dessas pessoas, mas os tokens de API delas voltam a funcionar, então olhe os donos que o comando diz. Uma sincronização completa no provedor encerra os tokens de todos que ele informa como desativados |
| Vínculos, contas do GitHub ligadas, contas de serviço, configurações | Como estavam. Leia a página Access e as configurações |
| O que foi apagado depois | Está de volta. Apague de novo, a partir da lista de pedidos que você guarda: a auditoria nunca tem o nome de quem foi apagado |
| Auditoria | As linhas escritas depois somem. Cada corrente ganha uma linha `database.restore` que diz qual foi o backup e o que foi encerrado, e as linhas seguintes têm números acima de todos os anteriores, então um coletor nunca vê um número para duas linhas |

### Um banco que o seu provedor traz de volta

A recuperação a um ponto no tempo de um provedor de nuvem não roda nenhum comando do Mitoshi. Rode este antes que um servidor inicie sobre esse banco; ele faz o mesmo que está acima, só não lê um backup:

```sh
MITOSHI_STORE='postgres://mitoshi_owner:...@db/mitoshi_restored?sslmode=verify-full' mitoshi restore --in-place
```

Quando ninguém o roda, o servidor percebe um banco assim sozinho. Todo servidor escreve um sinal de vida no banco uma vez por minuto (tabela `server_beat`), e dois casos contam como um banco que foi trazido de volta:

- **Um servidor inicia, e nenhum escreveu há mais de dez minutos.**
- **Um servidor continua rodando, e o banco é mais velho do que aquilo que este servidor escreveu.** Ele olha a cada minuto, e a cada cinco segundos enquanto o banco não responde. Uma troca de servidor do banco que perdeu as últimas escritas também conta.

Ele então encerra todas as sessões, escreve `database.behind` com a hora do último sinal de vida em cada corrente de auditoria, e diz no log quais tokens de API voltaram a funcionar. Um servidor que inicia faz isso antes de responder a alguém. `mitoshi_database_behind_total` conta essas vezes, para um alerta.

Não confie só nisso, porque um servidor não tem como saber tudo:

- Ele não sabe distinguir uma restauração de uma parada. Depois de mais de dez minutos sem nenhum servidor todos entram mais uma vez, mesmo que nada tenha sido restaurado.
- Ele não vê um banco que voltou menos de dez minutos quando nenhum servidor continuou rodando.
- Ele não tem como saber quais tokens foram revogados e quem foi desativado depois. Olhe a página Access, ou encerre todos os tokens com `mitoshi restore --in-place --revoke-tokens`, que também pode rodar ao lado de um servidor.
- Um armazenamento `file:` não tem sinal de vida. As sessões dele acabam a cada reinício, e os tokens de API voltam como na tabela acima.

### Um treino de restauração a cada trimestre

Um backup que nunca foi restaurado é só uma esperança. Uma vez por trimestre, em uma data que tem responsável:

1. Escolha o backup mais novo e um mais velho ao acaso; restaure cada um em um banco de teste com o `mitoshi restore` (os mesmos comandos de cima, nunca contra a produção).
2. Confira o resumo: o esquema é o da versão que você roda, os números de linhas fazem sentido perto dos da produção, cada corrente diz `ok`, e o último hash dela no backup é o que você anotou naquele dia.
3. Inicie um servidor sobre o banco de teste com uma cópia da configuração, sem `audit.streams` e `sinks` para que nada do treino chegue a outros sistemas, e abra o painel: a página de uma execução, a da auditoria, Settings, Access.
4. Meça o tempo do treino inteiro e compare com o seu RTO; registre a data, o backup, o tempo e o que quebrou, e depois apague o banco de teste e a pasta dos arquivos grandes.

O repositório faz o mesmo caminho em cada execução completa do CI: `go test ./internal/backup/...` enche um banco (execuções, linhas de auditoria de dois donos, configurações globais e de um dono, uma quarentena, um quadro compartilhado), faz o dump com o papel de backup, restaura em um banco novo, confere as linhas e as correntes, e confere que são recusados um esquema mais novo, um dump estragado, um papel sem `BYPASSRLS` e uma corrente alterada. Depois, `TestAServerGoesOnWithARestoredDatabase` roda servidores inteiros: um tem um backup e continua, outro inicia sobre o banco restaurado, e as sessões, os tokens, as configurações, os webhooks e os números da auditoria são como esta página diz. Rode na sua máquina com `mise run ci-local -- --only postgres` (ele inicia a imagem do Postgres do CI com o Docker; precisa de `pg_dump` e `pg_restore` da versão 17 ou mais nova no `PATH`, e pula essa parte quando eles faltam).

Um armazenamento `file:` é uma pasta: copie-a com o processo parado ou use uma cópia instantânea do sistema de arquivos.

## Atualizar o Mitoshi

<!-- description: Faça um backup, publique a imagem ou o programa novo, deixe as migrações rodarem no início e saiba quando dá para voltar atrás. -->

1. Leia nas notas da versão o que muda no esquema do banco.
2. Faça um backup (`mitoshi backup`, [Backup e restauração](#backup-and-restore)) e guarde-o até a versão nova rodar sem problemas.
3. Publique a imagem ou o programa novo. As migrações só andam para a frente e rodam no início; com várias réplicas, a primeira migra com uma trava, e as outras esperam.
4. Volte atrás publicando a versão anterior só se as notas disserem que a migração é compatível com ela; senão, restaure o backup em um banco novo com o programa anterior.
5. Confira `GET /healthz` (se está vivo, sem o banco) e `GET /readyz` (se está pronto, com uma consulta ao Postgres em até um segundo) e o reinício no registro de auditoria.

Quem vem de um build de antes de 23 de dezembro de 2026 servido por HTTPS: o cookie da sessão ganha um nome novo, e as pessoas continuam conectadas ([como](AUTH.md#session-lifetime-rotation-and-logout)). Enquanto réplicas das duas versões rodam lado a lado, uma de antes não conhece a pessoa que entrou por uma nova: pode ser preciso entrar mais uma vez, e um login em andamento pode ter de recomeçar.
