# Governança

<!-- description: O registro de auditoria e o envio dele, as versões das configurações, a retenção, o apagamento de dados e a página de conformidade do servidor do time. -->

Só para o servidor do time. Todo endereço de administração responde `401` sem uma sessão e `404` quando as regras negam o pedido, então nem a existência dele aparece.

## Registro de auditoria

`GET /api/admin/audit` precisa de `admin_audit` em um dono de repositórios (ou em `_system`, o do próprio servidor). Sem `tenant`, ele junta todos os donos que quem chama pode auditar.

| Parâmetro | Significado |
| --- | --- |
| `actor` | Parte do nome de quem agiu (`<idp subject>/<github login>`), ou do `name` abaixo, sem diferença entre maiúsculas e minúsculas |
| `action` | A ação exata, como `read_runs`, `login`, `audit.export` |
| `decision` | `allow` ou `deny`, lido do detalhe das decisões das regras |
| `resource` | Parte do alvo (`owner/name`), sem diferença entre maiúsculas e minúsculas |
| `since`, `until` | RFC 3339 ou `YYYY-MM-DD`; uma data em `until` inclui esse dia |
| `order` | `desc` (no início) ou `asc` |
| `limit`, `cursor` | O tamanho da página (de 1 a 500, no início 100) e o valor `next` da página anterior, que só o servidor entende |

A resposta é `{"entries":[{seq,tenant,t,actor,name,action,target,detail,decision,prev,hash}],"next":"...","more":true}`. Um filtro ou um cursor malformado recebe `400`.

`name` é o e-mail de quem agiu quando essa pessoa não tem um login do GitHub, para que ninguém precise ler só um identificador. Ele vem das sessões ativas: só está ali enquanto a pessoa está conectada e só para quem tem `admin_access`, e não fica em nenhuma linha, em nenhum hash nem em nenhuma exportação.

A página (**Settings, Audit log**) mostra cada evento como uma frase, junta em uma linha a mesma decisão repetida em até dez minutos, com o número de vezes, e guarda embaixo dela os códigos da linha (quem, a ação, o alvo, o detalhe, o pedido, o hash), cada um com um botão que o copia.

`GET /api/admin/audit/export?format=csv|ndjson` aceita os mesmos filtros e envia tudo o que combina, dono por dono, do mais antigo para o mais novo. Precisa de `admin_audit` e de `export`, que só o papel `admin` tem juntos, e escreve uma linha `audit.export` (o formato, os donos, os filtros) na corrente de `_system` antes do primeiro byte (se essa escrita falhar, a exportação é recusada). As células do CSV que começam com `=`, `+`, `-`, `@`, tabulação ou retorno de carro recebem um `'` na frente. Uma falha do armazenamento no meio do envio derruba a conexão, em vez de terminar um arquivo cortado como se estivesse completo.

### O que fica registrado

Toda linha diz quem agiu, a ação, o alvo e um detalhe. O detalhe sempre termina com `req=<request id> ip=<client address>`; o id do pedido é o `X-Request-Id` da resposta, então dá para ligar uma linha ao relato de uma pessoa. As mudanças administrativas trazem os hashes de antes e de depois (os 16 primeiros caracteres de um SHA-256 do JSON em forma canônica), nunca os valores:

| Ação | Detalhe |
| --- | --- |
| `flaky.quarantine`, `flaky.unquarantine` | `suite`, `test` e, quando tem um fim, `until`; o alvo é o repositório. Sem hashes: a própria lista de quarentena é o registro |
| `settings.update` | os campos mudados, `before_digest`, `after_digest` |
| `settings.ingest_token.rotate` | `outcome`, `before_digest`, `after_digest` (um hash cortado de cada token, nunca o token) |
| `settings.cache.clear` | `entries_before`, `entries_after` |
| `preferences.update` | `favourites` e `boards` (quantos), `before_digest`, `after_digest`; o alvo é `preferences` e quem age é a pessoa, nunca o conteúdo |
| `dashboard.share`, `dashboard.update`, `dashboard.delete` | um quadro que todos no servidor veem: `panels` (quantos), `before_digest`, `after_digest`; o alvo é o id dele, nunca o nome nem o conteúdo |
| `access.bindings.replace` | `before`, `after` (quantos), `before_digest`, `after_digest`, `persisted` |
| `access.revoke`, `scim.deprovision` | as sessões encerradas |
| `link`, `link.refused` | o provedor; em uma recusa, também o `reason`. O alvo é a conta do GitHub |
| `access.release` | `issuer` e `subject` da pessoa que perde a ligação; o alvo é a conta do GitHub. Com `via=command` e `operator` como quem agiu, quando foi `mitoshi access release` |
| `scim.user.create`, `scim.user.update`, `scim.user.patch`, `scim.user.delete`, `scim.user.reactivate` | `userName` e `active`; quem age é `scim` |
| `scim.group.create`, `scim.group.update`, `scim.group.patch`, `scim.group.delete` | `displayName` e quantas pessoas entraram e saíram; quem age é `scim` |
| `retention.sweep` | as linhas removidas e o resultado (quem age é `system`) |
| `ai.turn` | o provedor, o modelo, os tokens, o custo, as chamadas de ferramentas, o motivo do fim e os hashes SHA-256 do pedido e da resposta já sem os segredos (o texto só com `audit_content: full`) |
| `ai.denied`, `ai.budget` | o tipo da recusa, o código da regra ou o orçamento em questão; nenhum texto |
| `ai.conversation.delete` | o dono (o alvo é o id da conversa) |
| `session.rotated`, `session.revoked` | o motivo |
| `database.restore`, `database.behind` | um banco que foi [trazido de volta de um backup](DEPLOY.md#what-comes-back-with-a-backup), por um comando (quem agiu é `operator`) ou percebido por um servidor (`system`): `backup` (o nome dele, ou `in place` para um que o seu provedor trouxe de volta) ou `reason`, `until` (o último sinal de vida nele), `sessions_ended`, `tokens_revoked`, `tokens_kept`; na corrente `_system` também `tokens`, os nomes dos que voltaram a funcionar. Uma linha em cada corrente |

Uma decisão sobre um repositório que foi lido com o GitHub App para alguém sem conta no GitHub traz `via=github-app`, e o login dessa pessoa traz `access=without-github` ([Pessoas sem conta no GitHub](AUTHZ.md#people-without-a-github-account)).

Uma página sobre muitos repositórios, como a lista de execuções, decide sobre cada um deles. Cada recusa é uma linha própria. O que foi permitido é uma linha para cada repositório, até 20 deles; acima disso é uma linha para cada organização, com o alvo `<organization>/*` e um detalhe que termina com `repos=<how many> page=<which answer>`, por exemplo `allow rule=binding-viewer reason=allowed by rule repos=588 page=fleet/runs`. O que a pessoa abre depois disso, uma execução ou o log dela, é uma linha com o repositório, como sempre.

Um pedido por um repositório que nenhuma das checagens dele permitiu não está nesse registro: é um defeito do Mitoshi, contado em `mitoshi_out_of_reach_total` e escrito no log do servidor ([Isolamento entre tenants](SECURITY-MODEL.md#tenant-isolation)).

As tentativas que falham também são registradas, com um limite, para que uma enxurrada de recusas não encha o registro (`mitoshi_audit_denials_dropped_total` conta o que ficou de fora): as recusas das regras, `authz.unauthenticated`, `authz.repo-not-allowed`, `csrf.denied`, `ratelimit.auth`, `ratelimit.request`, `ingest.denied`, `webhook.denied`, `mcp.report.denied`, `scim.denied`, `authz.metrics`. O limite vale por pessoa e ação, ou por endereço e ação: 1 por segundo, e até 30 de uma vez.

### Como uma alteração aparece

Cada dono tem a própria corrente: o `hash` de uma linha é o SHA-256 do `prev` dela (o hash da linha anterior), do dono e da hora (em microssegundos), de quem agiu, da ação, do alvo e do detalhe, cada um com o tamanho na frente. `GET /api/admin/audit/verify` percorre todos os donos permitidos e responde `{"ok":bool,"tenants":[{tenant,ok,entries,legacy,anchored,broken_seq,reason,head}]}`. Ele aponta a primeira linha cujo hash não combina com o conteúdo (uma edição), cujo `prev` não combina com a linha anterior (uma exclusão ou uma troca de ordem), ou que não tem hash depois do começo da corrente.

O que ele não prova: quem consegue reescrever o armazenamento inteiro consegue calcular todos os hashes de novo. Guarde o `head` fora do servidor (um ticket, uma linha de log, um segundo sistema) em horas conhecidas; uma corrente que mais tarde não contém mais aquele hash foi reescrita. Quando a retenção remove linhas, a primeira que resta vira uma âncora (`anchored: true`); o `prev` dela é aceito, não conferido. As linhas escritas antes de a corrente existir são `legacy` e não estão cobertas.

No Postgres, um gatilho só deixa acrescentar linhas, e o papel do aplicativo não tem `DELETE` em `audit`. A retenção passa pela função `audit_prune(cutoff)`, que roda com o papel das migrações, recusa um corte de menos de um dia e anota o maior número removido de cada dono. Um gatilho mantém `audit_head` (o número e o hash mais novos de cada dono) fora do alcance do papel do aplicativo (só `SELECT`); `GET /api/admin/audit/verify` compara com ele a corrente percorrida, então um fim cortado ou uma corrente apagada aparece, e só as linhas removidas por `audit_prune` podem faltar. O armazenamento em memória e o em arquivos não têm essa âncora. A segurança por linha continua separando os donos.

### Envio da auditoria

`audit.streams`, no arquivo do servidor, envia o registro de auditoria a outros sistemas à medida que ele é escrito, até cinco deles:

```yaml
audit:
  streams:
    - id: siem
      kind: syslog
      address: siem.example.org:6514
      ca_file: /etc/mitoshi/siem-ca.pem
      cert_file: /etc/mitoshi/siem-client.pem
      key_file: /etc/mitoshi/siem-client.key
    - id: collector
      kind: https
      address: https://collector.example.org/services/collector/event
      token_file: /etc/mitoshi/collector-token
      scheme: Splunk
    - id: otel
      kind: otlp
      address: https://otel.example.org
      token_env: MITOSHI_OTEL_TOKEN
```

| Tipo | O que envia |
| --- | --- |
| `syslog` | Mensagens RFC 5424 sobre TLS, com os quadros da RFC 5425. Facility 13 (log audit), gravidade 6, ou 4 para uma recusa. A mensagem é o registro em JSON. `cert_file` e `key_file` ligam o TLS dos dois lados |
| `https` | Linhas de JSON, um evento em cada: `{"time","host","source":"mitoshi","sourcetype":"mitoshi:audit","event":{…}}`, a forma do HTTP Event Collector do Splunk, com `Authorization: <scheme> <token>` (`Bearer`, se `scheme` não disser outra palavra) |
| `otlp` | Logs do OpenTelemetry em JSON para `<address>/v1/logs`, com o registro como corpo e os campos dele como atributos `mitoshi.audit.*` |

Cada registro traz o que uma linha da exportação traz: `server`, `tenant`, `seq`, `t`, `actor`, `action`, `target`, `detail`, `decision`, `prev`, `hash` e `actor_ref`. Um campo com mais de 8 KiB é cortado, e o registro diz `clipped`.

O que ele promete:

- **Nada se perde enquanto o outro lado está fora do ar.** O próprio registro de auditoria é a reserva. Um envio guarda uma marca por corrente, a última linha que o outro lado aceitou (a tabela `audit_marks`, ou `audit-marks.json` no armazenamento em arquivos), e continua dali depois de uma recusa, de um reinício ou de uma troca de líder. A espera entre as tentativas cresce de um segundo até um minuto. O armazenamento em memória esquece as marcas junto com o registro.
- **Pelo menos uma vez.** Uma linha pode chegar duas vezes, por exemplo quando uma conexão cai antes da resposta. `tenant` e `seq` identificam uma linha.
- **Na ordem de cada corrente.** Entre dois donos não há uma ordem.
- **Uma falta aparece.** `prev` é o `hash` da linha anterior do mesmo dono, então quem lê confere se cada registro segue o último, e pode calcular o `hash` de novo como [acima](#tamper-evidence) (com `ref:<actor_ref>` no lugar de quem agiu, quando `actor_ref` está presente). Quando faltam linhas, porque a retenção as removeu antes do envio ou porque alguém o fez, o próprio envio acrescenta um registro com a ação `audit.stream.gap`, que diz quais.
- **Um banco restaurado também aparece.** A corrente continua a partir do estado do backup, então o `prev` do próximo registro é um hash mais velho que o último que você conhece, e esse registro é `database.restore` ou `database.behind`. Os registros de antes ficam com os números deles: os de depois de uma restauração começam acima, na hora em milissegundos.
- **Com um limite.** O que espera é o registro de auditoria, que `retention.audit_days` limita. Um lado que fica fora do ar por mais tempo que isso perde as linhas mais antigas, com um registro da falta.
- **Um só remetente.** Com `platform.mode: ha`, uma réplica lidera a função `audit-stream`; as outras assumem quando ela some.

O syslog não tem uma resposta que diga "recebi". Um lote conta quando o sistema do outro lado o confirmou e a conexão continua de pé cinco segundos depois; se ela cai antes disso, o lote sai de novo. Prefira `https` ou `otlp` onde uma perda dentro do coletor precisa aparecer.

`from: start` envia as linhas que o servidor ainda tem; se você não disser nada, o envio começa pela próxima. O nome em `id` guarda a posição: outro nome começa um envio novo. O começo de um envio também está no registro de auditoria, como `audit.stream.added`.

`GET /api/admin/audit/streams` precisa de `admin_audit` e responde `{"streams":[{id,kind,target,state,behind_rows,behind_seconds,last_sent,since,error}]}`, com o estado `on_time`, `behind` (uma linha espera há mais de um minuto), `failing` ou `not_started`. Todas as réplicas respondem o mesmo. `/metrics` tem:

| Série | Significado |
| --- | --- |
| `mitoshi_audit_stream_behind_seconds{stream}` | A idade da linha mais antiga que não foi enviada. Crie um alerta acima de 300 |
| `mitoshi_audit_stream_behind_rows{stream}` | As linhas que não foram enviadas, contadas até 10000 |
| `mitoshi_audit_stream_failing{stream}` | 1 enquanto o outro lado não aceita registros |
| `mitoshi_audit_stream_sent_total`, `_failures_total`, `_gaps_total`, `_refused_total` | O que este processo enviou, tentou de novo, anunciou como falta, e o que um receptor OTLP recusou de vez |

Os registros saem do servidor com os nomes das pessoas e os endereços delas. Apagar alguém aqui não alcança uma cópia lá. Um token nunca passa por HTTP simples, a não ser para esta mesma máquina, e nunca segue um redirecionamento.

## Configurações com versões

Com `platform.settings: database` (que `platform.mode: ha` já inclui), os vínculos de acesso e as seções `detectors`, `polling`, `dashboard` e `sinks` ficam no Postgres (`settings_versions`, migração `0013`), e não nos arquivos. Cada chave só cresce e tem versões: uma mudança insere a versão `n+1` só quando quem edita viu a versão `n`, então duas edições ao mesmo tempo não podem valer as duas; a que perde recebe `409` e carrega de novo. Cada mudança escreve a linha de auditoria dela no mesmo passo, e se a auditoria falha a mudança é abandonada.

- `PUT /api/admin/access/bindings` aceita `expected_version`; `GET /api/admin/access` devolve `version`. O primeiro início cria a versão 1 (feita por `config`) a partir de `auth.bindings`; `auth.bindings_file` é recusado no modo `ha`.
- `PATCH /api/settings` escreve as chaves que mudou, com as versões esperadas. Uma chave que o arquivo já define é do arquivo e responde `409`. `GET /api/settings` devolve `source`, `versions` e `managed`.
- `GET /api/settings/versions?key=<detectors|polling|dashboard|sinks>` lista o histórico (a versão, o hash, quem e quando); `POST /api/settings/rollback` com `{key, version, expected_version}` escreve um conteúdo antigo como uma versão nova e registra `settings.rollback` na auditoria.
- As réplicas carregam de novo com um aviso de `platform.bus` e conferem as versões a cada 30 segundos, e então aplicam na hora os detectores, as consultas e os vínculos.
- A tabela de preços do CI é a chave global `cost`, editada por `GET` e `PUT /api/settings/cost` com a mesma checagem de versão e uma linha de auditoria (`settings.update`, com os hashes de antes e de depois); cada pedido lê a versão atual, então as réplicas concordam sem carregar de novo. Sem `platform.settings: database` ela fica na memória.
- A escolha de cada organização sobre a IA lê o mesmo lugar (a chave `ai`, para aquela organização), com a mesma checagem de versão e a mesma auditoria.

## Retenção

```json
"retention": {"runs_days": 365, "samples_days": 30, "logs_days": 7, "audit_days": 365, "e2e_days": 90}
```

Um campo de fora, ou com `0`, recebe o valor do início (os antigos `retention_days.samples` e `.analyses` ainda dão o primeiro valor de `samples_days` e de `runs_days`). `-1` guarda aquele tipo para sempre. Qualquer outro valor tem de ser pelo menos 1, e `audit_days`, pelo menos 30. `runs_days` também remove as análises e os resultados de testes das execuções, a nota de que uma execução foi anunciada e os números de uso diário do assistente. `audit_days` também remove os tokens de API que acabaram há esse tempo e o valor aleatório de cada nome que nenhuma linha da auditoria usa mais. `e2e_days` remove os resultados guardados dos testes de ponta a ponta (os resultados, o texto dos erros, os passos e os dados sobre as mídias; as mídias em si ficam nos artefatos do GitHub).

No Postgres, `samples` é dividida em partições por dia (UTC): a limpeza cria com antecedência `platform.postgres.partitions.ahead_days` partições (no início 7) e derruba cada partição cujo dia inteiro termina no corte de `samples_days` ou antes, então vencer não custa a exclusão de linhas nem deixa espaço perdido. Por isso uma medição vive até um dia a mais que `samples_days`. Uma medição de um dia sem partição (o relógio errado de um runner, ou um dia antes da primeira partição) vai para a partição `samples_default`; a limpeza apaga as linhas dela que passaram do corte. A manutenção roda no início e todos os dias em cada pod; as duas chamadas usam uma trava, então podem repetir e rodar ao mesmo tempo sem risco. O armazenamento em arquivos e o em memória continuam removendo linhas. `audit` e `runs` não têm partições: a corrente da auditoria não pode cair com uma partição, e a chave primária de `runs` não tem uma coluna de tempo.

O que cada tabela guarda e o que encerra uma linha dela está no [modelo de segurança](SECURITY-MODEL.md#every-table).

Uma limpeza diária (a primeira no início) aplica isso no armazenamento em arquivos e no Postgres e anota o último resultado. O armazenamento em memória nunca é limpo. `logs_days` vale quando `platform.blobs` e `platform.logs.index` estão ligados (veja [CONFIG.md](CONFIG.md#blob-store-and-job-logs)): o log guardado de um job recebe a validade de `logs_days`, a limpeza derruba a partição do dia das linhas indexadas (`log_chunks`, até um dia depois, como `samples`), apaga as linhas de `job_logs` que passaram do corte e remove do armazenamento de arquivos grandes o objeto vencido e a referência a ele. `-1` guarda os logs para sempre. Com esse armazenamento desligado, os logs crus dos jobs não são guardados, e só um cache limitado na memória os tem.

As medições dos jobs terminados são fechadas em um único bloco comprimido (`sample_chunks`, gzip do mesmo JSON) depois que a execução termina, ou depois de uma hora sem medições novas. Fechar muda como elas são guardadas, não as respostas: `samples_days` vale para os blocos pelo dia da primeira medição deles, então um bloco cai com a partição daquele dia. Um lote atrasado entra na tabela de uso e vai para o bloco no próximo fechamento. `GET /api/retention` (qualquer pessoa conectada) mostra as opções, se a limpeza está valendo e a última delas; é também o bloco `retention` de `GET /api/config`, que a página Settings lê.

## Apagamento de dados

`POST /api/admin/erasure/user`, `/repo` e `/org` (a ação `admin_erasure`, do papel `admin`) removem uma pessoa, um repositório ou uma organização. Abra **Settings, Access, Erase** para fazer o mesmo no painel.

| O que | Corpo | Remove |
| --- | --- | --- |
| Pessoa | `{"login":"octocat"}` ou `{"sub":"..."}` | as sessões ativas (e o login fica bloqueado por dez minutos), a ligação com a conta do GitHub, as sessões MCP, as conversas, as mensagens e o uso do assistente, as configurações pessoais com os quadros da pessoa, as execuções que a pessoa segue e o nome dela no registro de auditoria, no histórico das configurações e na lista de quarentena |
| Repositório | `{"repo":"acme/web"}` | as execuções, os jobs, as medições e os blocos delas, as linhas de log e o índice delas, as análises, as marcas de fim, o estado da quarentena, quem segue as execuções dele, os trabalhos na fila que o citam, os vetores de busca, tudo o que está guardado das respostas do GitHub sobre ele (as respostas, os logs dos jobs, os pull requests, as visões e as listas das execuções e o que foi lido dos artefatos dele) e os objetos de log que nenhum outro repositório do mesmo dono usa (cada objeto tem o nome do seu conteúdo, então um que é dividido fica) |
| Organização | `{"owner":"acme"}` | tudo o que é desse dono, o que está guardado das respostas do GitHub sobre os repositórios dele, todos os objetos em `t/<tenant>/`, os dados do assistente e as versões das configurações dele |

Toda chamada aceita `"dry_run":true` e então responde `{scope,target,dry_run,tables,blobs,total,confirm}` e não muda nada. Um apagamento de verdade precisa de `"confirm"` igual ao valor `confirm` que o ensaio devolveu (o login, `owner/name` ou o dono, sem diferença entre maiúsculas e minúsculas). Um administrador não consegue apagar a conta com que está conectado.

Tire um repositório da lista que o servidor segue antes de apagá-lo: um servidor que ainda o segue o lê de novo do GitHub. O que o servidor no ar tem dele na memória acaba quando o servidor reinicia.

Na auditoria: um ensaio escreve `erasure.<scope>.preview`. Um apagamento de verdade escreve primeiro `erasure.<scope>.start`, e não roda quando essa linha não pode ser escrita, e depois `.done` com as contagens (pares `table=n` e `blobs=n`), ou `.failed` depois de um erro. Nada do que foi apagado é escrito. Uma pessoa só aparece nessas linhas como `user:` e os doze primeiros caracteres do SHA-256 da identidade, então um pedido para provar um apagamento pode ser respondido calculando-o de novo. As linhas de uma pessoa e as de um repositório vão para a corrente do dono ou para `_system`; as de uma organização vão para `_system`.

Um quadro que a pessoa compartilhou com todos fica como está: ele é da empresa, e a linha dele não diz o nome de ninguém. Que foi essa pessoa que o compartilhou, mudou ou apagou só está no registro de auditoria, onde o apagamento põe um pseudônimo no lugar dela. O título de um quadro é um texto que alguém digitou: se ele diz o nome de uma pessoa, quem tem `share_dashboards` dá outro.

Um apagamento não é uma transação só. Cada tabela é um comando à parte, e os objetos são apagados depois das referências a eles, então uma falha no meio do caminho deixa um resto menor: repita o pedido e ele continua dali, e um objeto que perdeu a referência também é achado pela limpeza de órfãos. Só um apagamento roda por vez em um servidor.

### A auditoria e o apagamento

A corrente calcula o hash com quem agiu, então esse nome não pode ser trocado sem mais nada. Desde a migração `0025`, as linhas novas usam no hash uma **referência** à pessoa, no lugar do texto: `ref = SHA-256(salt, actor)`, com um valor aleatório de 16 bytes guardado em `audit_actors`, uma linha por dono e por pessoa. A linha também guarda o nome legível, para mostrar. A verificação confere, com o valor aleatório, se o nome ainda combina com `ref`.

Apagar uma pessoa roda `audit_redact_actor` (uma função que roda com o papel das migrações, como `audit_prune`; o gatilho só a deixa mudar as colunas de quem agiu), que troca o nome em cada linha dela por `erased:<first 16 digits of ref>` e depois apaga o valor aleatório. O `ref`, todos os outros campos e todos os hashes ficam como eram, então a corrente, as ligações e a âncora `audit_head` continuam conferindo, o pseudônimo é o mesmo em todas as linhas da pessoa naquele dono, e nada mais o liga a ela depois que o valor aleatório some. Um nome alterado depois de um apagamento ainda é percebido: uma linha cujo nome não está preso a um valor aleatório nem é o rótulo de apagado falha na verificação.

As linhas escritas antes de `0025` usam no hash o próprio nome e não podem ser reescritas sem quebrá-lo. O apagamento marca uma linha dessas como `redacted`: o nome vira o pseudônimo, a ligação com a linha anterior continua sendo conferida, mas o hash dela não é mais calculado de novo, porque o texto original sumiu de propósito. `GET /api/admin/audit/verify` mostra quantas são, por dono, em `redacted`. As correntes que já existem não ganham outra âncora nem são reescritas, então toda exportação e todo `head` guardado fora do servidor continuam conferindo. As linhas novas nunca precisam disso.

O que fica de propósito: a corrente de auditoria de uma organização apagada (ela registra o próprio apagamento), as linhas em que um administrador agiu sobre outra pessoa (por exemplo, os detalhes de `access.resolve`, os alvos de `access.revoke` e as linhas de `access.release` citam a pessoa; elas saem com a retenção), os vínculos globais (valem para o servidor inteiro), o nome de um repositório apagado nos favoritos ou nos quadros de alguém ou em um quadro que todos veem (quem o guarda tira o bloco; ninguém consegue ler nada por ele) e o armazenamento em memória e em arquivos, onde não dá para apagar uma pessoa, porque as linhas de auditoria usam o nome no hash (`501`). Os backups, as exportações já entregues, o próprio GitHub e o provedor de identidade estão fora do servidor.

## Regras como código

As regras de acesso ficam na configuração do servidor, ali mesmo ou em `policy_file`; as duas formas juntas são recusadas.

```json
"policy": {"version": 1, "roles": {"admin": ["platform"]}, "rules": [{"id": "admins", "effect": "allow", "subject": {"roles": ["admin"]}}]}
```

O formato, o "não" quando nada permite e a ordem das regras estão em [AUTHZ.md](AUTHZ.md). A página Policy lê `GET /api/admin/policy/rules` (os papéis, o que cada um permite, as regras em ordem; as ligações de contas ficam de fora). `POST /api/admin/policy/check` avalia um pedido inventado sem mudar nada:

```json
{"subject":{"login":"ana","email":"ana@corp.example","groups":["platform"],"claims":{}},"action":"export","resource":{"owner":"o","name":"web","topics":["x"],"visibility":"private"}}
```

Ele responde `{"allow":false,"rule":"default-deny","reason":"...","roles":["admin"],"matched":{...rule}}`. Precisa de `admin_audit` em algum dono, exige o `Origin` do endereço público, recusa campos desconhecidos e corpos com mais de 64 KiB e registra `policy.check` só com a ação (nunca com a pessoa).

## As regras do assistente

O assistente começa desligado em dois níveis: o de quem opera (`ai`, na configuração do servidor) e o da organização (`/api/admin/ai`, a ação `admin_ai`). Usá-lo precisa de `use_ai` naquele dono. `ai/policy.Decide` é uma função pura da configuração de quem opera, da escolha da organização, de quem chama e de um medidor de uso: ela nega em qualquer dúvida (um nível desligado, um provedor ou um modelo fora da lista permitida, um orçamento gasto, um medidor que não pode ser lido) e devolve os tipos de dados que um provedor pode ver. Cada escrita nas configurações entra na auditoria como `ai.settings.update`, com os hashes de antes e de depois, e é abandonada se a auditoria falhar.

O texto do CI só chega a um modelo dentro do envelope de resultado de ferramenta de `internal/ai/envelope`: um único texto JSON sob uma marca fixa, `untrusted`, e um aviso, primeiro sem os segredos (`internal/redact`) e depois cortado em um limite de bytes, então nenhum byte de um log consegue abrir ou fechar uma seção.

## Conformidade

`GET /api/admin/compliance` devolve a versão e o commit do build (dos ldflags ou das informações de build do Go), a versão do Go, o estado da prova de origem, o resumo do SBOM, a política de dependências e os links para a análise.

- Versão, commit e prova de origem: definidos na compilação com `-ldflags "-X github.com/versatile-sh/mitoshi/internal/server/governance.buildVersion=1.2.3 -X .../governance.buildCommit=<sha> -X .../governance.buildProvenance=<attestation url>"`. `declared` quer dizer que o build diz ter uma prova de origem; confira-a com [VERIFY.md](VERIFY.md). O servidor não consegue conferir a si mesmo.
- SBOM: um build com `-tags sbom` e o arquivo CycloneDX em `internal/server/governance/sbom.cdx.json` o leva dentro do programa, e o resumo conta os componentes e as licenças. Os arquivos de uma versão ainda não fazem isso: eles trazem os SBOMs ao lado do programa, e a página diz "not embedded" para eles.
- Política de dependências: só licenças permissivas (MIT, BSD-2-Clause, BSD-3-Clause, Apache-2.0, ISC), nenhuma copyleft, a biblioteca padrão em primeiro lugar. A lista de módulos vem das informações de build do programa; a análise de cada pacote está em [DEPENDENCIES.md](DEPENDENCIES.md).

Isso é uma evidência para analisar, não uma certificação; veja [SECURITY-HOMOLOGATION.md](SECURITY-HOMOLOGATION.md).
