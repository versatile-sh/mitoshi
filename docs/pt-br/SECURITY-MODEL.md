# Modelo de segurança

<!-- description: O que o Mitoshi guarda, quem pode ler, o que pode dar errado e qual controle responde a cada risco. -->

O que o Mitoshi guarda, quem pode ler, o que pode dar errado e qual controle responde a cada risco. Para relatar uma vulnerabilidade, siga o [SECURITY.md](../../SECURITY.md).

Os controles do armazenamento (a segurança por linha, o alcance de um pedido, a auditoria em que só se acrescenta, a retenção) ficam em `internal/store` e `internal/reach`. Os da camada HTTP (sessões, a conferência dos webhooks e do OIDC, os limites, os eventos de auditoria) ficam em `internal/server` e são testados ali. O [checklist](SECURITY-HOMOLOGATION.md) diz onde cada controle é aplicado e qual teste o comprova.

## Inventário de dados

| Dado | De onde vem | Para quê |
| --- | --- | --- |
| Dados das execuções: workflow, branch, SHA do commit, título, login de quem iniciou, estado, horários, endereços | API do GitHub e webhooks | A lista de execuções e as tendências |
| A revisão (`rev`) de cada execução guardada e o horário da última mudança dela no GitHub (`github_updated_at`), e os avisos entre réplicas, feitos de ids e da revisão | O servidor | As réplicas concordam sobre o que mudou, e uma atualização mais velha nunca passa por cima de uma mais nova; com `platform.mode: ha`, cada pod lê as execuções do Postgres, e não do GitHub |
| Nomes de jobs e etapas, tempos, resultados, rótulos dos runners | API do GitHub | Durações, divisão dos shards, caminho mais longo |
| Medições do runner: contadores de CPU, memória, disco e rede, números de pressão do sistema, os **nomes dos executáveis** dos processos mais pesados, contadores do andamento dos testes | O comando `sample` dentro do job | O consumo de cada etapa, os achados de saturação |
| Resultados dos testes: nomes, resultados, durações, texto dos erros e etapas, e, nos testes de navegador, um índice das capturas de tela, dos vídeos e dos traces | Os relatórios que um job envia como artefatos | A aba Tests, os testes instáveis, as comparações entre execuções |
| Logs dos jobs, só com um [armazenamento de arquivos grandes](#blob-store-logs-and-sealed-samples), e no início só os dos jobs que falharam | API do GitHub | A busca nos logs |
| Análises: os achados e os números por trás deles | O servidor as calcula | O histórico, "melhor ou pior do que antes" |
| Pessoas: o identificador no provedor de login, o login do GitHub, o e-mail e os grupos; os nomes e endereços do diretório, quando o provedor os envia por SCIM | GitHub, o provedor de login | O login e as permissões |
| Credenciais: o token do GitHub de uma sessão, criptografado; ids de sessão e tokens de API, só como SHA-256 | O login, as configurações | Conferir um pedido; uma cópia da tabela não abre nada |
| Escolhas de uma pessoa: repositórios seguidos, quadros, configurações das visões, sob um hash do login | O painel | A mesma visão em todos os aparelhos |
| Perguntas ao assistente e as respostas dele | A pessoa e o modelo | Uma conversa pode continuar depois |
| Linhas da auditoria: horário, quem, ação, alvo, endereço do cliente | O servidor | Saber quem fez o quê |

[Todas as tabelas](#every-table) diz o que o banco guarda e o que encerra uma linha. Com `platform.mode: ha`, o servidor guarda toda execução que lê ou recebe (com a mesma política de tenant e sem nenhuma tabela nova); em um servidor único, só o comando local `run` escreve na tabela de execuções.

Uma medição do runner não tem campo para linhas de log, credenciais, argumentos de processos, variáveis de ambiente, código ou artefatos: o sampler anota o nome de um programa e descarta tudo o que vem depois.

Títulos, nomes de testes, textos de erro e linhas de log são textos livres de outras pessoas. Eles ainda podem conter informação sensível, e são textos em que não se confia. O painel os mostra como texto: ele não escreve nenhum HTML a partir de dados (`TestTheDashboardWritesNoHTMLFromData`), e a política da página só deixa rodar os arquivos de script do servidor (`TestSecurityHeadersAreComplete`). A descrição de um pull request vem do GitHub como HTML. Ela é montada de novo a partir de uma lista de elementos permitidos, sem scripts, estilos nem imagens (`web/src/features/prs/HtmlBody.test.tsx`).

## Permissões de cada modo

| Modo | Credencial | Pode ler | Pode escrever no GitHub |
| --- | --- | --- | --- |
| `serve` e `watch` | O token da própria pessoa (`GH_TOKEN`, `gh auth token`) | O que esse token pode ler | Nada por conta própria. Uma pessoa pode configurar o webhook de um repositório ([**Set up events**](guide/22-data-sources.md#register-the-webhook-from-settings)) e, com `github.actions.write` ligado, rodar de novo, cancelar, disparar, aprovar e fazer o merge ([as ações no GitHub](CONFIG.md#github-actions)) |
| `server` | A instalação do GitHub App ([seis direitos, só de leitura](guide/06-team-server.md#the-rights-of-the-app)) e a identidade do visitante no GitHub | Os repositórios em que o App está instalado **e** a que o visitante tem acesso ([uma exceção](AUTHZ.md#people-without-a-github-account), desligada até que um vínculo a peça) | Nada por conta própria. O webhook e as ações precisam de direitos de escrita que o App não pede, e uma ação roda com o token da pessoa que a pede |
| `sample` em um job | Com `relay: otlp`, o token OIDC do job, preso a uma audiência; com `relay: checkrun`, o token do GitHub do job | Nada, a não ser os jobs da própria execução quando o runner não diz o número dele | Nada por conta própria: as medições vão para um artefato da execução ou para o seu servidor. Com `relay: checkrun`, elas vão para um check run, o que precisa de `checks: write` ([os jeitos de enviar](guide/04-sampler-action.md#relays)) |
| `analyze`, `mcp` | O token de quem chama | O mesmo que o `serve` | Um comentário no pull request com `analyze --comment` e um status de commit com `analyze --status`, só quando você pede |

## Como os tokens são tratados

- No modo local, o token vive dentro do processo. O navegador fala com o servidor local; ele nunca recebe o token, e o servidor nunca o repete em uma resposta. O token vai nos pedidos ao GitHub dele e a mais nenhum lugar. Testes fazem um token inventado passar por pedidos que falham e o procuram em cada saída, em cada resposta e em cada arquivo, também depois de uma quebra do programa (`TestACommandThatFailsNeverSaysTheTokenOfTheGitHubCLI`, `TestAServerWhoseGitHubFailsNeverSaysTheTokenOfTheGitHubCLI`, `TestACrashNeverPrintsTheTokenOfTheGitHubCLI`).
- No modo de servidor, a chave privada do App é lida de um arquivo, e os tokens de instalação são criados na memória e valem uma hora. O segredo do webhook e o segredo do cliente vêm de uma variável de ambiente ou de um arquivo; uma configuração que traz o próprio segredo é recusada (`TestParseConfigRefusesLiteralSecrets`). Nenhum deles é escrito no armazenamento, nos logs ou nas mensagens de erro.
- Uma pessoa entra com o GitHub ou com o provedor de login da empresa. A decisão sobre um repositório fica em cache por no máximo 60 segundos. Uma transmissão ao vivo confere o acesso quando abre e de novo a cada sinal, de 15 em 15 segundos (`TestStreamEndsWhenTheSessionIsRevoked`).
- No token OIDC de um job são conferidos a assinatura, o emissor, a audiência e a validade, e ele diz a que repositório, execução e tentativa as medições pertencem. Uma medição que cita outra execução é recusada (`TestIngestOIDC`). O sampler informa o id do job, e um job que não faz parte da execução é recusado. A assinatura HMAC dos webhooks é conferida em tempo constante.
- Os cookies de sessão são assinados, HttpOnly e SameSite=Lax. Configure o endereço público com HTTPS para ligar o Secure, o HSTS e o prefixo `__Host-` nos nomes, com o qual o navegador só aceita um cookie deste host, e não de outro site do mesmo domínio. Uma sessão termina em um limite absoluto (12 horas no início) e, quando isso está configurado, depois de um tempo sem uso; o id dela é trocado no login e quando os papéis mudam. Um pedido de escrita que leva o cookie precisa vir da origem do próprio servidor.

## Isolamento entre tenants

O tenant é o dono do repositório no GitHub, uma organização ou uma pessoa. Quatro camadas separam um tenant do outro, e todas teriam de falhar para um dado passar de um para o outro:

1. **A decisão.** Cada rota pergunta à guarda por uma ação em um repositório, em um tenant ou no servidor inteiro ([a matriz de rotas](AUTHZ.md#route-authorization-matrix)).
2. **O alcance do pedido** (`internal/reach`). No modo de time, um pedido começa com um alcance vazio, e só uma decisão acrescenta algo a ele: uma ação permitida em um repositório acrescenta esse repositório, um token de job conferido acrescenta o repositório da execução dele, uma ação de auditoria permitida acrescenta as linhas daquele tenant, o direito de usar o assistente acrescenta as linhas daquela organização para as conversas dela, um selo que quem opera abriu acrescenta o repositório dele, o direito de mudar os quadros que todos veem acrescenta as linhas do próprio servidor, e uma ação permitida no servidor inteiro acrescenta tudo. Todo método de todo armazenamento que recebe um repositório ou um tenant, e toda leitura com o token do GitHub App, pergunta antes ao alcance. Assim, uma rota que esquece a conferência, ou que confere um repositório e lê outro, recebe um erro e nenhum dado. Isso é um defeito, e nunca uma resposta normal: é contado em `mitoshi_out_of_reach_total` e escrito no log com o nome da rota, e os testes falham quando algum pedido deles causa um.
3. **O escopo do comando no banco.** As transações do armazenamento definem `app.tenant` só para elas, a partir do dono no nome do repositório, e recusam um repositório de outro dono. O trabalho do próprio servidor não tem um pedido: as consultas ao GitHub e as limpezas alcançam todos os tenants, e um trabalho da fila fica preso a um deles com `store.WithTenant`.
4. **Segurança por linha obrigatória** no Postgres em toda tabela que guarda dados de um tenant, para o papel `mitoshi_app`, que não é dono de nenhuma tabela e não consegue contornar uma política. Um curinga de manutenção deixa as limpezas ler e apagar em todos os tenants; um pedido que não foi permitido no servidor inteiro não consegue usá-lo.

`audit` e `audit_head` não têm uma política com curinga: o único jeito de ler as linhas de um tenant é dizer o nome dele. Duas funções do dono do esquema olham todas as correntes, e nenhuma entrega uma linha: `audit_tails()` dá o último número e o último hash de cada corrente, para o [envio da auditoria](GOVERNANCE.md#audit-stream), e `audit_actor_scan()` dá os nomes, em cada corrente, que são de uma pessoa que está sendo apagada.

O modo local não fica preso a um alcance: uma pessoa só é dona da máquina, do token e dos arquivos.

`samples` é uma tabela dividida em partições: a tabela principal, `samples_default` e cada partição de um dia têm a segurança por linha obrigatória com a política do tenant, então uma leitura direta de qualquer partição também fica isolada. O papel da aplicação só tem privilégios na tabela principal. Ele cria e derruba partições por duas funções `SECURITY DEFINER` (`samples_ensure_partition(date)`, `samples_drop_partitions_before(timestamptz)`) que pertencem ao dono do esquema, com um `search_path` fixo, e com o `EXECUTE` retirado de `PUBLIC` e dado ao `mitoshi_app`; elas só aceitam datas e horários, e montam os nomes a partir deles com `%I`. Por isso os pods podem rodar com um papel de login que não muda o esquema (veja [o papel com que o servidor roda](DEPLOY.md#runtime-login-role)).

Configure `mitoshi_role=mitoshi_app` para trocar de papel depois da migração. Ao iniciar, o servidor confere que o papel em vigor não é superusuário nem tem BYPASSRLS, e se recusa a rodar se for ou tiver (`MITOSHI_ALLOW_PRIVILEGED_DB=1` passa por cima disso durante o desenvolvimento).

## Arquivos grandes, logs e medições fechadas em blocos

Opcional (`platform.blobs`, `platform.logs`, veja [Referência da configuração](CONFIG.md#blob-store-and-job-logs)); no início, desligado.

- **Separação entre tenants.** A chave de um objeto é `t/<tenant>/<kind>/<sha256>`; ela vem do conteúdo, então dois tenants nunca dividem um objeto, e a linha que aponta para ele em `blob_refs` leva o tenant. `blob_refs`, `job_logs`, `log_chunks` e `sample_chunks` têm a segurança por linha obrigatória com a política do tenant, como as outras tabelas; só as limpezas usam o curinga de manutenção, e então agem tenant por tenant.
- **O conteúdo dos logs.** O log de um job é uma saída do CI em que não se confia, e pode conter segredos que o runner não conseguiu esconder. No início (`failed`), só os logs dos jobs que falharam são guardados. O objeto é o log como o diagnóstico já o lê (sem os códigos ANSI, com no máximo 5 MB), comprimido com gzip; o índice da busca guarda um trecho dele (nomes das etapas, linhas de erro e de aviso e trechos das falhas; todas as linhas com `all`), cortado em 2048 bytes por linha e 20000 linhas por job. No S3, o objeto é criptografado com SSE-KMS (a política do bucket em [Instalar em um servidor](DEPLOY.md#blob-store) recusa escritas sem criptografia e HTTP simples). A busca fica nos repositórios que a pessoa pode ler, tenant por tenant, e nunca passa de um tenant para outro.
- **Downloads com endereço assinado.** O endereço vale no máximo 300 s, para uma única chave, como `attachment`, e só é dado para objetos grandes e depois que uma linha da auditoria (`blob.presign`) foi escrita. O servidor nunca escreve um endereço desses no log.
- **Credenciais.** As opções do S3 trazem os nomes das variáveis de ambiente, nunca os valores; o erro de uma variável que falta diz só o nome dela.
- **Partições.** `sample_chunks` e `log_chunks` são divididas em partições como `samples`, criadas e derrubadas por funções `SECURITY DEFINER` com um `search_path` fixo, e com o `EXECUTE` dado só ao `mitoshi_app`.
- **Um limite conhecido.** Um objeto cuja referência foi renovada enquanto a limpeza o apagava pode deixar uma referência sem objeto; quem lê volta à origem (o GitHub) quando o objeto falta, então nada errado é devolvido.

## Resultados e mídia dos testes de ponta a ponta

Os [relatórios de ponta a ponta](guide/27-end-to-end-tests.md) vêm do CI e podem ter sido escritos por um pull request de um fork, então cada byte é tratado como hostil.

- **Leitura.** Os arquivos compactados são lidos com limites de entradas, de bytes descompactados (contados durante a leitura, nunca o tamanho declarado), de testes, de etapas e de texto. Caminhos absolutos, `..`, barras invertidas, links, entradas criptografadas e nomes repetidos ficam de fora, e nenhuma entrada é gravada com o próprio nome. O texto perde os códigos de controle e de escape e é mostrado como texto. Um ranking lê as execuções guardadas até um limite de execuções, de resultados e de texto, então muitos relatórios assim não enchem a memória do servidor.
- **Pedidos ao armazenamento.** O endereço de curta duração que o GitHub assina para um artefato fica na memória e nunca chega a um log, a um erro ou ao navegador. O token do GitHub não é enviado para ele, só HTTPS é seguido, e com o github.com um endereço privado ou da própria máquina é recusado.
- **Mídia.** O cliente envia um id de mídia que não diz nada, e só o índice guardado da execução autorizada sabe o que ele é; ele não consegue citar um caminho, um artefato ou um endereço. PNG, JPEG, WebP, GIF, WebM e MP4, reconhecidos pelos bytes, são mostrados; todo o resto é um anexo. Toda resposta leva `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff` e uma política de recursos só para a mesma origem. Nenhuma página de relatório e nenhum visualizador de outra ferramenta é servido. Os pedidos têm um limite por pessoa, e um download é auditado como `e2e.download`.
- **Replays.** Um trace ou uma gravação contém páginas inteiras escritas por outra pessoa; elas são mostradas como [documentos parados](#pages-of-a-replay).
- **Permissão.** Os resultados precisam de `read_runs`; o texto dos erros, as etapas e a mídia precisam também de `export`, porque uma tela pode mostrar dados que o GitHub não esconde.
- **CSV.** O nome de um teste ou de uma branch pode ser uma fórmula de planilha. Uma célula que começa como uma recebe um apóstrofo na frente, em todo arquivo CSV desses resultados.
- **Guardados.** `e2e_runs`, `e2e_tests` e `e2e_media` têm a segurança por linha obrigatória com a política do tenant e fazem parte do apagamento de um repositório e de uma organização, junto com a leitura de cada artefato que está em cache. Com `tests.media: off`, nenhuma mídia e nenhum replay é servido.

### As páginas de um replay

Um [replay](REPLAY.md) mostra as páginas de um teste de navegador em cada etapa. Uma página dessas é a entrada mais hostil que o Mitoshi tem: um pull request pode pôr nela qualquer marcação, estilo ou imagem, e quem a abre está conectado.

| O que poderia dar errado | O que impede | O que comprova |
| --- | --- | --- |
| Um script da página roda | A página é desmontada e escrita de novo a partir de uma lista de elementos e atributos permitidos: sem scripts, sem tratadores de eventos, sem `javascript:`, sem plug-ins, sem `<meta>` nem `<base>`. A política do documento tem `default-src 'none'` e nenhum `script-src`, e o frame fica em um sandbox sem `allow-scripts` | `TestHostileDocumentsBecomeStillPictures` e `FuzzPage`, `web/e2e/replay.e2e.ts` |
| Ela lê a sessão ou o painel | O `sandbox` no cabeçalho e no frame dá a ela uma origem opaca: sem cookies, sem armazenamento, sem acesso à página de fora. A política do painel não muda; ele só aceita frames da própria origem | `web/e2e/replay.e2e.ts` |
| Ela envia algo para fora, ou avisa alguém de que foi aberta | Estilos, imagens e fontes são endereços `data:` dentro do documento. Todos os outros endereços são trocados, nos atributos e nas folhas de estilo, e a política recusa o que sobrar. Sem formulários, sem links, sem `ping`, sem busca antecipada de DNS, com `no-referrer` | `TestRewriteCSS` e `FuzzRewriteCSS`, `web/e2e/replay.e2e.ts` |
| Ela é aberta sozinha, ou em um frame de outro site | Ela só é servida para um frame (`Sec-Fetch-Dest`), com `frame-ancestors 'self'`, `X-Frame-Options` e uma política de recursos só para a mesma origem. Aberta sozinha, ela ainda teria o `sandbox` do cabeçalho | `TestAPageOfAReplayIsServedAsAHostileDocument`, `web/e2e/replay.e2e.ts` |
| Ela se parece com o Mitoshi e pede uma senha | Ela é desenhada dentro de um frame identificado do visualizador, não recebe teclas nem foco, e nenhum formulário dela pode ser enviado | `web/e2e/replay.e2e.ts` |
| Um arquivo compactado pequeno enche a memória ou o disco | Há limites de entradas, de bytes descompactados contados durante a leitura, de eventos, etapas, elementos, atributos, profundidade, estilos que importam uns aos outros e documentos internos; o que uma página pode ler e escrever é contado antes de ser feito. No máximo quatro replays ficam abertos, dois são lidos por vez, e o arquivo privado não tem nome | `TestPagesThatGrowWithoutEndAreRefused`, `TestSheetsThatImportEachOtherEnd`, `TestATraceThatUnpacksWithoutEndStopsAtItsLimit`, `TestHostileRecordings`, `FuzzTrace` e `FuzzRecording` |
| Um caminho do arquivo compactado ou um arquivo de código leva a outro lugar | As entradas são procuradas pelo nome dentro do arquivo compactado e nunca são gravadas com ele; um arquivo de código é um que a gravação traz, nunca um arquivo do servidor | `TestPathsInsideATraceNeverLeaveIt` |
| Um cliente pede o replay de outra execução | A rota recebe os ids de um teste e de um arquivo, e só o índice guardado da execução autorizada sabe o que eles são; as regras são as da mídia | `TestAReplayNeedsExport`, `TestOnlyARecordedAttemptOpens` |
| Uma senha digitada em um teste aparece | O gravador escreve `••••••••` no lugar do valor de um campo de senha e do que a configuração cita, na página e na etapa, antes que qualquer coisa saia do navegador. O Playwright grava os traces sem isso, então a leitura esconde o valor dos campos de senha e da etapa que preencheu um | `TestSecretsStayOutOfPagesAndSteps`, `web/e2e/replayRecorder.e2e.ts` |

O que fica: uma página pode mostrar o que o teste tinha na tela, então um replay precisa de `export`, como uma captura de tela. O leitor de estilos do navegador ainda lê o que a página trouxe; ele faz isso em um frame com sandbox, como com qualquer imagem. A página parada foi conferida no Chromium; o Firefox e o Safari têm as mesmas regras para o `sandbox` e para a política, mas nenhum teste nosso roda neles.

## Os arquivos sobre a interface

Os arquivos sobre [a interface e a acessibilidade dela](guide/30-interface-and-accessibility.md) vêm dos mesmos artefatos e são tratados do mesmo jeito: limites de arquivos, linhas, elementos, texto e memória, texto sem códigos de controle, e uma célula de planilha que nunca começa uma fórmula.

- **O que um coletor envia.** Nomes, lugares e endereços dos controles, para um arquivo na máquina que roda os testes. Ele não abre nenhuma conexão, e nunca escreve o valor de um campo, uma parte do endereço depois do ponto de interrogação que não esteja nas regras dele, um cookie ou um cabeçalho.
- **O que fica de um resultado.** O HTML que uma ferramenta de acessibilidade cita é lido para tirar o papel e o nome acessível, e depois é descartado. Valores, números e endereços de e-mail não fazem parte de um nome. Um endereço de ajuda só é guardado quando está no domínio documentado das regras.
- **Permissão.** Telas, controles e regras precisam de `read_runs`; o texto de uma ferramenta sobre um elemento precisa também de `export`.
- **Guardados.** `interface_runs` tem a segurança por linha obrigatória com a política do tenant e faz parte do apagamento de um repositório e de uma organização. Ela fica guardada pelo mesmo tempo que os resultados dos testes de navegador.

## O selo

`GET /badge/<owner>/<repo>.svg` é a única rota que dá um resultado sem uma sessão, para os repositórios que quem opera o servidor lista em [`badges`](CONFIG.md#badges).

- **O que fica aberto.** Uma entrada abre um repositório, pelo nome exato dele em ASCII; não há padrões, e um arquivo encontrado pelo nome em uma pasta de trabalho não pode conter uma. O repositório também precisa ser seguido pelo servidor, então o selo se fecha quando ele deixa de ser seguido.
- **Descobrir nomes.** Todo outro endereço recebe um mesmo `404`, também quando nenhum selo está aberto, e uma branch ou um workflow que não está na lista recebe a imagem de `unknown`. As duas coisas são decididas pela configuração, antes que um armazenamento, uma execução ou um cache seja lido. Só a grafia da configuração segue para uma consulta.
- **O que ele diz.** `passed`, `unknown` ou um número de testes que falharam. Nada do pedido, do repositório ou da execução está na imagem, nos cabeçalhos ou no erro dela.
- **Custo.** Nada é lido do GitHub. Um resultado fica guardado por um minuto, para no máximo 512 endereços, e é calculado um por vez, com um limite de 5 segundos. Um pedido abandonado não deixa para trás uma resposta errada.
- **Navegador.** `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff`, nenhum cookie e nenhum cabeçalho de CORS. `Cross-Origin-Resource-Policy` é `cross-origin` só nesta rota, porque um README é outro site.
- **Um limite conhecido.** A classe de uma execução vem do evento dela: as execuções de `workflow_run` e `issue_comment` contam para a branch em que rodam, então um workflow que testa ali o código de um pull request pode mudar o selo daquela branch.

## O cartão de um link

Um chat lê um link com um robô que não tem sessão, e mostra o que leu a todos no chat. Por isso o [cartão de um link](guide/03-the-portal.md#the-card-of-a-link), as marcas no cabeçalho de uma página e a imagem em `/card/`, é público em todo servidor.

- **O que fica aberto.** Uma execução, um pull request ou um repositório só é mostrado quando `GET /api/run`, `GET /api/pr` ou `GET /api/overview` responde por ele sem uma sessão e sem o endereço de uso único de um servidor local: no modo local, quando esse endereço não é exigido, para um repositório que o servidor segue. Um cartão se fecha quando o repositório deixa de ser seguido, e também a imagem que já tinha sido desenhada. No modo de time, todo cartão é o cartão geral, também para um repositório público e para quem está conectado, porque quem lê um cartão não é quem enviou o link.
- **Descobrir nomes.** Para todos os outros endereços, a página e a imagem são as gerais: mesmo status, mesmos cabeçalhos, mesmos bytes. Isso é decidido só pelo endereço, antes que um armazenamento, uma lista, uma política ou o GitHub seja consultado, e não escreve nenhuma linha de auditoria, então nem a resposta nem o tempo dela dizem se um repositório, um pull request ou uma execução existe. Um endereço de outra forma em `/card/` recebe um mesmo `404`.
- **O endereço de uso único.** O robô que prepara a prévia de um link recebe o cartão geral antes que o parâmetro `access` seja olhado, então um endereço enviado em um chat ainda funciona para a pessoa. Ele fica fora de `/api/`. O `User-Agent` que diz ser um robô não abre nada: ele leva ao cartão geral.
- **Textos do CI.** Títulos, branches e nomes de jobs perdem os caracteres de controle e de direção, são cortados em 300 sinais e escapados como HTML. Na imagem eles são só contornos feitos com as fontes que estão no programa; um sinal que essas fontes não têm fica de fora. Nada é carregado de fora, e nenhuma parte de um pedido vira o nome de um arquivo.
- **Custo.** Nada é lido do GitHub, e uma execução não passa a ser acompanhada por causa do cartão dela. Um cartão fica guardado por 5 segundos, e as imagens por uma hora em no máximo 16 MiB; no máximo quatro execuções são lidas e duas imagens desenhadas ao mesmo tempo, e um pedido espera no máximo 5 segundos por cada uma. A imagem geral é desenhada uma vez e nunca espera. Uma imagem mostra no máximo 1.000 jobs.
- **Navegador.** As imagens levam `Content-Security-Policy: default-src 'none'; sandbox`, `nosniff`, nenhum cookie, nenhum cabeçalho de CORS, e `Cross-Origin-Resource-Policy: cross-origin`.
- **Um limite conhecido.** O endereço em um cartão vem do pedido quando o servidor não tem `public_url`. Um proxy na mesma máquina que repassa um `X-Forwarded-Host` de quem chama deixa essa pessoa escolhê-lo, para a única resposta que ela recebe; ele nunca fica guardado.

## O link de um quadro

**Copy link** (copiar o link), na lista de um quadro, põe o arranjo dele no endereço: os nomes dos blocos, os tamanhos, os repositórios a que os blocos estão presos, um título, o intervalo de tempo e os filtros da página. Não há dados nele, nem um token, nem o nome de uma pessoa, e o servidor não guarda nada por causa dele.

- **O endereço não é confiável.** `web/src/features/board/layoutCode.ts` o lê como um arranjo e como mais nada. Se uma parte falta ou sobra, se um tamanho ou um nome não pode existir, se há mais de 24 blocos, mais de 6 linhas e colunas umas dentro das outras ou mais de 6.000 caracteres, a página o recusa por inteiro e diz isso. O título aparece como texto, em uma linha de no máximo 60 caracteres, sem caracteres de controle e sem os que viram a direção do texto.
- **Ele não dá acesso.** Cada bloco pergunta à mesma API que as outras páginas, com a sessão de quem o lê. Um bloco sobre um repositório que essa pessoa não pode ler não pergunta nada e diz isso, e um bloco que esta versão não conhece faz o mesmo. Abrir um link não muda nada do que está guardado para a conta.
- **O que ele diz.** Quem recebe o link lê os nomes dos repositórios que estão nele, e o log de acesso de um proxy na frente do servidor também. Um bloco cujo repositório quem envia não pode ver fica de fora.

## O que o assistente busca

`search_logs`, no assistente, usa `internal/ai/retrieval` sobre `log_chunks` e, quando os vetores estão ligados, sobre `chunk_embeddings`.

- **A autorização antes da ordem.** O tenant da conversa e os repositórios que a pessoa pode ler (`read_runs` e `export`, conferidos em cada repositório) vão para o armazenamento como condições em SQL, dentro da consulta que é ordenada e limitada; nada é filtrado em Go depois que os melhores resultados foram escolhidos, então um repositório que a pessoa não pode ler não aparece nem empurra uma linha permitida para fora da lista. O pacote recusa um tenant vazio, curinga (`*`, `_system`) ou malformado, e todo repositório cujo dono não é o tenant. A política do tenant em `log_chunks` e `chunk_embeddings` (segurança por linha obrigatória) é uma segunda camada.
- **Os vetores são dados derivados.** `chunk_embeddings` tem a mesma coluna do tenant, a mesma conferência e a mesma política obrigatória que `log_chunks`; o papel da aplicação só tem os privilégios da tabela, e o índice é criado por uma função `SECURITY DEFINER` com um `search_path` fixo, que aceita o nome de um modelo e um tamanho, e mais nada. Os vetores viajam como textos passados em parâmetros; o nome do modelo, que é escrito dentro da condição do índice, é antes conferido com um padrão fixo.
- **Esconder segredos e sair para a rede.** O texto passa por `internal/redact`, que esconde os segredos, antes de virar um vetor, e o texto da pergunta também. Um provedor de vetores `external` obedece a `ai.egress.allowed_hosts`, e os textos e as perguntas de um tenant só viram vetores quando a opção `ai` dele está ligada e marca `log_excerpts`; um provedor `private` só precisa dessa autorização. Qualquer outro tenant recebe a lista por palavras e nunca chega ao provedor. Os vetores ainda podem revelar o sentido do texto de que vieram: trate a tabela com o mesmo cuidado que as linhas de log.
- **Retenção.** As linhas de vetores cuja linha de log foi removida pela retenção são apagadas pelo próximo trabalho de vetores do tenant; o trabalho do início lista os tenants de `job_logs` e `chunk_embeddings`, então um tenant cujas linhas já venceram todas também é limpo.
- **Instruções escondidas no texto.** As linhas que a ferramenta devolve são saída do CI em que não se confia, e ficam sob a chave `untrusted` do resultado, como todo outro texto de log.

## Extensões

Uma [extensão](guide/31-extensions.md) é uma pasta no disco do servidor que acrescenta detectores, leitores de testes, destinos de avisos, blocos, preços ou links. Quem consegue escrever naquela pasta decide o que o Mitoshi faz com as execuções, então ela merece a mesma confiança que o arquivo de configuração.

| Uma extensão pode | Uma extensão não pode |
| --- | --- |
| Criar achados, sempre com o próprio nome, e acrescentar resultados de testes às execuções | Mudar ou esconder o que outra extensão ou um detector do Mitoshi diz |
| Enviar o que o modelo dela diz de uma execução para um endereço que quem opera o servidor pôs em uma variável `MITOSHI_EXT_*` ou na pasta de segredos | Como dados, ler qualquer outra variável ou um arquivo fora da pasta dela e daquela pasta, ou seguir um redirecionamento com um segredo |
| Acrescentar um gráfico sobre dados que o leitor da página já pode ver, e um link com os valores escapados | Rodar um script na página, ou mostrar a uma pessoa um repositório que ela não pode ler |
| Rodar um programa próprio, quando quem opera o servidor permite programas: sem shell, com um ambiente vazio, com limites de tempo, de saída e de quantos rodam ao mesmo tempo | Ser instalada, ou receber a permissão de rodar um programa, pela página ou pela API |

- Um programa não roda em um sandbox: ele tem os direitos do usuário que roda o servidor. Em um servidor do time os programas ficam desligados até `extensions.programs: true`; `pins` e `pinned_only` só aceitam conteúdo que foi revisado.
- A pasta nunca é a de um repositório, e uma configuração que foi encontrada pelo nome em uma pasta de trabalho não pode indicar uma.
- Toda vez que uma extensão é carregada, mudada, removida, recusada, ligada, desligada ou lida à mão, uma linha da auditoria leva o hash da pasta.
- Relatórios e textos que vieram de uma execução são dados: um mapeamento tem limites de tamanho, de profundidade e de resultados, e um modelo escapa cada valor para o lugar em que ele fica.

## Retenção

| Dado | No início | Opção |
| --- | --- | --- |
| Execuções, análises, resultados de testes e os números de uso do assistente | 365 dias | `retention.runs_days` |
| Medições do runner | 30 dias | `retention.samples_days` |
| Logs dos jobs | 7 dias | `retention.logs_days` |
| Resultados de ponta a ponta: resultados, texto dos erros, etapas, dados sobre a mídia | 90 dias | `retention.e2e_days` |
| Linhas da auditoria, e tokens de API depois do fim deles | 365 dias, no mínimo 30 | `retention.audit_days` |
| Conversas e mensagens do assistente | 30 dias | a opção `retention_days` da organização (`PUT /api/admin/ai`); a limpeza roda de hora em hora |

Zero ou um campo que falta escolhe o valor do início, e `-1` guarda aquele tipo para sempre; as antigas `retention_days.samples` e `.analyses` ainda dão o valor a `samples_days` e `runs_days`. Qualquer outro valor precisa ser de pelo menos 1 dia, e `audit_days` de pelo menos 30 (`internal/server/retention/retention.go`).

O servidor do time inicia uma limpeza quando começa e a repete uma vez por dia, em todo armazenamento menos o `memory`, que acaba com o processo. Ela escreve uma linha de auditoria `retention.sweep` com as linhas removidas. No Postgres, a auditoria é cortada pela função `audit_prune(cutoff)` (veja [Governança](GOVERNANCE.md#retention)). Os arquivos grandes guardados são limpos de hora em hora. A auditoria em memória tem no máximo 10.000 linhas.

Continuam com quem opera o servidor: os backups e as cópias do banco, que guardam dados além desses prazos, e tudo o que foi copiado para fora por exportações ou pelo [envio da auditoria](GOVERNANCE.md#audit-stream).

### Todas as tabelas

O que cada tabela do banco guarda, e o que encerra uma linha dela. O apagamento de um repositório, de uma organização ou de uma pessoa encerra as linhas dele a qualquer momento ([Governança](GOVERNANCE.md#data-erasure)). Um teste compara esta lista com as migrações, então uma tabela nova não aparece sem uma linha aqui.

| Tabela | Guarda | Uma linha termina |
| --- | --- | --- |
| `runs`, `analyses`, `test_results` | As execuções com os jobs delas, os achados, os testes de cada job | `runs_days` |
| `run_completions` | Quais execuções já foram anunciadas aos destinos dos avisos, para que duas réplicas não anunciem uma duas vezes | `runs_days` |
| `ai_usage` | Os tokens e o custo do assistente, por pessoa, modelo e dia | `runs_days` |
| `samples`, `sample_chunks` | As medições dos runners, como chegam e depois fechadas em blocos | `samples_days` |
| `job_logs`, `log_chunks` | O índice dos logs guardados e os trechos que a busca lê | `logs_days` |
| `chunk_embeddings` | Os vetores desses trechos, quando estão ligados | Com o trecho |
| `blob_refs` | O endereço, o tamanho e o tipo de cada objeto guardado | Com o log a que pertence; a limpeza de cada hora então apaga o objeto |
| `e2e_runs`, `e2e_tests`, `e2e_media` | Os resultados, o texto dos erros, as etapas e o índice das capturas de tela e dos vídeos | `e2e_days` |
| `interface_runs` | Quais controles os testes de uma execução usaram, e os problemas de acessibilidade das páginas dela | `e2e_days` |
| `test_quarantine` | Os testes silenciados: quem, quando, por quê | Quando uma pessoa tira o teste dali |
| `audit` | O registro de auditoria | `audit_days` |
| `audit_actors` | O sal que liga um nome às linhas dele no registro de auditoria | Com a última dessas linhas |
| `audit_head`, `audit_marks` | O último hash de cada corrente; até onde cada envio da auditoria chegou | Nunca; uma linha para cada organização e envio, sem nenhuma pessoa nela |
| `ai_conversations`, `ai_messages` | As perguntas e as respostas do assistente | O `retention_days` da organização, ou quando a pessoa as apaga |
| `ai_turns` | Uma resposta que está sendo escrita | Minutos |
| `sessions` | As pessoas conectadas e os tokens de API pessoais: nome, identificador, hash do id da sessão; o token do GitHub, criptografado | Na saída, ou depois de `session.ttl_minutes` (12 horas); a linha por trás de um token de API acaba com ele, no máximo depois de `tokens.max_days` |
| `login_states`, `device_flows` | Um login em andamento | 10 e 15 minutos |
| `mcp_sessions` | Os agentes conectados | Uma hora sem uma chamada |
| `identity_links` | Qual conta do GitHub é de uma pessoa de um provedor de login: emissor, identificador, login e dia | Quando um administrador a solta, ou a pessoa é apagada |
| `identity_revocations` | As pessoas cujas sessões foram encerradas | Quando nenhuma sessão mais velha pode valer |
| `scim_users`, `scim_groups`, `scim_group_members` | O diretório que o provedor de login escreve | Quando o provedor as apaga |
| `api_tokens` | O nome, o dono, os escopos e o SHA-256 de cada token | `audit_days` depois que ele foi revogado ou venceu |
| `service_accounts` | As contas para automação | Quando um administrador as apaga |
| `settings_versions` | Todas as versões das configurações e dos vínculos, com quem as mudou | Fica, porque é o caminho de volta para uma versão mais velha |
| `user_preferences` | Os repositórios seguidos, as configurações das visões e os quadros de uma pessoa, sob um hash do login | Quando a pessoa é apagada |
| `shared_dashboards` | Os quadros que todos no servidor veem: nome, arranjo e os repositórios dos blocos deles, nenhuma pessoa | Quando alguém com `share_dashboards` o apaga |
| `run_follows` | Quais execuções uma pessoa segue, o que foi visto por último de cada uma e os destinos que ouvem como ela termina, sob um hash do login | Um dia depois do fim da execução, ou quando a pessoa deixa de segui-la |
| `webhook_deliveries` | Os ids das entregas já tratadas | 48 horas |
| `jobs` | O trabalho em segundo plano: ids, nunca conteúdo | Quando termina; um que falhou, depois de 14 dias |
| `cache_entries` | As respostas do GitHub, e o que cada job fez com os caches dele, como o log contou, só no modo local | As mais velhas primeiro, acima de 256 MB; os logs dos jobs já acima de 128 MB |
| `schema_migrations` | As versões do esquema | Nunca |
| `server_beat` | Uma linha: quando um servidor escreveu pela última vez neste banco, e um contador, com os quais um servidor percebe um banco que voltou de um backup | Nunca |

## Os limites de um pedido

Um servidor do time limita todas as rotas (`LimitRequests` em `internal/server/guard/limits.go`, `LimitAuth` em `internal/server/guard/security.go`). O modo local tem uma pessoa só, e apenas os limites de tamanho e de tempo.

| O quê | Limite | Resposta |
| --- | --- | --- |
| Pedidos de um endereço | 500 por segundo, com picos de 5.000 | `429` |
| Pedidos de uma sessão ou de um token | 50 por segundo, com picos de 600 | `429` |
| Pedidos de um endereço respondidos ao mesmo tempo | 1.024 | `429` |
| Pedidos de uma sessão ou de um token respondidos ao mesmo tempo | 64 | `429` |
| Todos os pedidos respondidos ao mesmo tempo | 4.096 | `503` |
| Corpo | 1 MiB; as rotas em que máquinas escrevem têm um limite próprio, de no máximo 25 MiB (o webhook) | `413` |
| Cabeçalhos | 64 KiB | `431` |
| Tempo para perguntar | 10 segundos para enviar os cabeçalhos, 30 segundos para o pedido inteiro | A conexão se fecha |
| Tempo para responder | 28 segundos para o servidor responder, 30 segundos até quem pediu ter a resposta | `504` com o código `timed_out`, e depois a conexão se fecha. Uma leitura diz quando pedir de novo e continua do que já foi lido; uma mudança diz que uma parte dela pode ter acontecido |
| A leitura que continua por trás de uma resposta | Uma execução, 5 minutos, com 64 execuções ao mesmo tempo em cada consulta ao GitHub; as execuções de uma página de estatísticas, 15 minutos, com quatro leituras de um tipo ao mesmo tempo | Ela termina, e o próximo pedido continua do que já foi lido |
| Transmissão ao vivo | Termina quando quem lê não recebe nada por 15 segundos, por mais devagar que leia no resto do tempo, e no próximo sinal quando a sessão acabou | A conexão se fecha e o lugar dela fica livre |

Algumas rotas têm um tempo próprio (`internal/server/patience.go`), porque o trabalho delas é demorado por natureza: 10 minutos para um vídeo, um trace e a gravação de um teste, 5 minutos para conferir o registro de auditoria e 30 minutos para baixá-lo, 16 minutos para um apagamento, e 11 minutos para uma vez do assistente. Uma mudança continua quando quem a pediu vai embora, para que nunca fique pela metade porque alguém fechou uma página, e mesmo assim termina com o tempo do pedido dela.

Algumas rotas são mais rígidas: o login e as mudanças de um administrador (2 por segundo para cada endereço, com picos de 60), e as medições, as entregas de webhook, os relatórios e o SCIM (10 por segundo para cada endereço, com picos de 20). As rotas em que máquinas escrevem contam por endereço, e não por token, porque muitos jobs dividem um token.

Uma recusa leva `Retry-After`, conta em `mitoshi_requests_refused_total` pelo motivo, e um `429` vai para o registro de auditoria como `ratelimit.request`, ele mesmo com um limite de ritmo. `/healthz` e `/readyz` sempre passam, então uma enxurrada de pedidos não faz o orquestrador reiniciar um servidor que funciona; todas as checagens de um mesmo segundo dividem uma pergunta ao banco.

O que esses limites não fazem: cada réplica conta sozinha, todos atrás de um proxy que não está em `trusted_proxies` contam como um endereço, e uma enxurrada vinda de muitos endereços é a rede na frente do servidor que precisa parar.

## Registro de auditoria

Logins, decisões das regras de acesso, mudanças de administração, credenciais recusadas, escritas recusadas por virem de outro site, limites atingidos, limpezas da retenção e eventos de webhook são escritos no registro de auditoria, cada um com o id do pedido e o endereço do cliente ([o que fica registrado](GOVERNANCE.md#what-is-recorded)). As recusas têm um limite de ritmo. Uma mudança de um administrador cuja linha não pode ser escrita responde `500` (`TestSettingsPatchFailsClosedWhenTheAuditWriteFails`); qualquer outra linha que não pode ser escrita deixa um alerta no log do servidor.

Para o papel da aplicação, na tabela só se acrescenta (ele não tem `UPDATE` nem `DELETE`), e gatilhos do banco recusam mudanças e o esvaziamento dela. Uma linha cita a pessoa pelo identificador no provedor de login e pelo login do GitHub, nunca por um token; o endereço do cliente é o que os proxies de confiança repassam.

## Modelo de ameaças (STRIDE)

| Ameaça | Exemplo | Controle |
| --- | --- | --- |
| Falsificação de identidade | Um webhook forjado; um job que envia medições de outra execução; uma sessão roubada | O HMAC do webhook conferido em tempo constante; o token OIDC com o emissor e a audiência fixos, e a identidade da execução tirada dos claims; cookies assinados, com Secure sob HTTPS; tokens de instalação de curta duração |
| Adulteração | Mudar o histórico ou as linhas da auditoria; o nome de uma etapa escrito para alterar a interface | Uma auditoria em que só se acrescenta, com permissões e gatilhos; o papel da aplicação não consegue reescrever a tabela da auditoria; o texto do CI é mostrado como texto, em uma página que só roda os scripts do servidor |
| Repúdio | Uma pessoa nega ter visto uma execução privada | Toda decisão permitida de um pedido está no registro de auditoria com a pessoa, a ação e o repositório (`TestAuditRecordsEveryDecision`); as recusadas também, até 30 de uma vez e depois uma por segundo para cada pessoa e ação (`TestDeniedDecisionsAreAuditedButRateLimited`). Qual execução foi aberta não está, e uma conferência que se repete sozinha não escreve nada: a de uma transmissão aberta e a de uma lista que deixa de fora o que a pessoa não pode ler |
| Vazamento de informação | O tenant A lê o tenant B; segredos em medições; o token no navegador | Segurança por linha obrigatória, com uma exceção para a manutenção; as medições só trazem nomes de processos; os logs dos jobs só são guardados com `platform.logs.index` ligado, em uma chave do tenant, criptografados com KMS no S3 e com só um trecho no índice; o token nunca sai do servidor; uma resposta só é comprimida para o próprio painel, então o tamanho dela não diz nada a outro site (BREACH) |
| Negação de serviço | Uma enxurrada em uma rota, no recebimento de medições ou no webhook | [Os limites de um pedido](#limits-of-a-request) em todas as rotas, limites de medições por execução, um armazenamento em memória com tamanho máximo |
| Ganho de privilégio | O papel da aplicação escreve em todo lugar; um pod invadido | Permissões só de leitura no GitHub; um papel da aplicação sem `BYPASSRLS`; sem root, com o sistema de arquivos só de leitura, sem capabilities, com seccomp; indique os blocos CIDR do GitHub para a saída à rede |

## Cadeia de suprimentos

- As GitHub Actions deste repositório são fixadas pelo SHA do commit.
- As dependências só têm licenças permissivas (MIT, BSD, Apache-2.0, ISC). Uma versão para quando um módulo Go ou um pacote do painel tem outra licença (`tools/release/archives.sh`, `tools/release/web-sbom.sh`). O driver do Postgres é o `pgx` (MIT).
- Os programas são estáticos (`CGO_ENABLED=0`, `-trimpath`) em uma imagem distroless sem root. Uma versão é iniciada à mão e compila o painel a partir do lockfile dele. Ela tem arquivos assinados, assinaturas das imagens, prova de origem, e listas de componentes (SBOM) do programa e do painel. [Confira as provas](VERIFY.md) antes de usar.
- O Dependabot propõe as atualizações (Go, npm, Bun, GitHub Actions, Docker, Docker Compose e Helm). Quem mantém o projeto as revisa e faz o merge.

## Mapa dos controles

| Norma | Exigência | Onde é atendida |
| --- | --- | --- |
| SOC 2 CC6 (acesso lógico) | Menor privilégio, autenticação, separação entre tenants | Permissões do App só de leitura, identidade do OAuth conferida no GitHub, OIDC para máquinas, segurança por linha obrigatória, papel da aplicação que não a contorna |
| SOC 2 CC7 (operação e monitoramento) | Detectar anomalias e responder a elas | Registro de auditoria em que só se acrescenta, `/healthz` e `/metrics`, relatos de vulnerabilidades pelo SECURITY.md |
| SOC 2 CC8 (gestão de mudanças) | Mudanças controladas e revisadas | CI com o detector de corridas e a suíte do Postgres, actions fixadas, migrações com versão que só andam para a frente, versões com tag |
| LGPD art. 6 (minimização, finalidade) | Coletar só o necessário | As medições trazem nomes de processos, e nenhum log, argumento, segredo ou código. Os logs dos jobs só são guardados com um armazenamento de arquivos grandes, no início só os dos jobs que falharam, por 7 dias. Logins, textos livres e identificadores podem conter dados pessoais |
| LGPD art. 15 e 16 (fim do tratamento) | Apagar quando a finalidade termina | Uma limpeza diária com prazos que você escolhe para execuções, medições, logs e auditoria, mais o apagamento a pedido; a retenção do registro de auditoria é por idade, e não por pessoa; os backups ficam com quem opera o servidor |
| LGPD art. 18 e 46 (direitos, segurança) | Acesso, eliminação, proteção | O apagamento auditado de uma pessoa, de um repositório ou de uma organização por um administrador, com um ensaio e uma confirmação digitada ([Governança](GOVERNANCE.md#data-erasure)); as linhas de auditoria de uma pessoa trocam o nome dela por um código, então a corrente de hashes continua conferindo. Quem opera o servidor ainda avalia os pedidos nos backups, nas exportações e no provedor de login, que o servidor não alcança |

Este mapa mostra como os controles se encaixam nas normas; ele não é uma certificação.
