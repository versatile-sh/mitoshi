# Assistente de IA (opcional)

<!-- description: Ligue o assistente que responde a perguntas sobre as suas execuções: os provedores, o que sai do seu servidor, o que a conversa mostra e a API. -->

O Mitoshi pode oferecer um assistente que responde a perguntas sobre as suas execuções com as mesmas ferramentas só de leitura do servidor MCP. Ele **começa desligado**, e nada no Mitoshi depende dele: sem ele, todas as páginas, os comandos, o painel no terminal e o servidor MCP funcionam igual.

## Estado

A ligação com os provedores (Anthropic, qualquer endereço compatível com a OpenAI, servidores locais como Ollama ou vLLM), a lista de ferramentas, a remoção de segredos, a política de IA, a API de conversa e o bloco de conversa no painel já existem. O bloco e a aba dele em Settings só aparecem enquanto quem opera o servidor mantém o assistente ligado; com ele desligado, o painel não carrega nada desse código. Você também pode chamar a API de conversa direto ou usar o seu próprio agente pelo [servidor MCP](15-agents.md).

## O bloco de conversa

Abra **Ask Mitoshi** (pergunte ao Mitoshi) pelo botão de brilho na barra do topo, pela busca de comandos ou com a tecla `a`. Ele se abre à direita, então a página por trás não sai do lugar, e você já pode digitar a pergunta.

- **Sobre o que é a pergunta** fica acima do campo: o repositório, e a execução, o job ou o pull request da página em que você está. Tire um para deixá-lo de fora, e **Undo** o traz de volta. Sem um repositório, o bloco oferece a lista deles. Depois da primeira pergunta isso vira uma linha que não muda mais, porque o servidor a guarda com a conversa. Comece uma conversa nova para perguntar sobre outra coisa.
- A resposta aparece enquanto é escrita. **Stop** a encerra, e o texto até ali fica.
- O que o assistente leu é uma lista acima do texto que ele escreveu a partir dela. Abra uma linha para ver o que ele encontrou, como uma tabela, um link para uma execução, uma lista de achados, uma comparação, linhas de log ou o resumo de um pull request, e o que foi perguntado. Um resultado para o qual o painel não tem uma visão aparece como texto simples. Uma conversa salva guarda o que um passo perguntou, mas não o que encontrou, então os passos reabertos dizem isso.
- **Past conversations** lista as suas: abra uma ou apague. **Delete** pergunta mais uma vez na mesma linha. **New** começa outra conversa.
- Abaixo de cada resposta está qual modelo a deu e quanto custou; aponte para a linha para ver os tokens. Um erro diz o que aconteceu e o que fazer em cada caso: orçamento gasto, provedor fora do ar, resposta cortada, limite de tempo, política, falta de um vínculo com o GitHub, assistente desligado para a sua organização ou perguntas demais ao mesmo tempo.

A sua pergunta e os dados que as ferramentas leem podem chegar ao provedor de modelo que a sua organização escolheu. O bloco sempre diz isso abaixo do campo da pergunta.

## O que ele pode fazer

O assistente só lê. Ele chama as mesmas ferramentas que um cliente MCP, com as mesmas checagens de permissão por repositório e as mesmas linhas de auditoria:

| Ferramenta | Responde |
| --- | --- |
| `list_runs`, `get_run` | Quais execuções existem; os jobs, as etapas, as durações, a parte de cada uma no job, os conjuntos de shards e o uso da máquina de uma execução |
| `analyze_run` | Para onde vai o tempo: caminho mais longo, processador ou memória no limite, divisões desiguais |
| `compare_runs` | O que ficou mais lento ou mais pesado em relação a uma execução anterior |
| `get_findings`, `get_insights`, `get_trend` | Os achados, os insights e a tendência de 7 e de 30 dias de um workflow |
| `get_diagnosis`, `search_logs`, `get_fix_prompt` | Por que uma execução falhou, as linhas de log que combinam e um pedido de correção para um agente de código |
| `get_pr` | Um pull request com o resumo dos checks dele |

O texto que vem do CI (logs, anotações, nomes de etapas) é passado ao modelo como dado em que não se confia, em um envelope fixo e já sem os segredos, então instruções escondidas em um log nunca são seguidas.

## Ligue

São duas chaves, e as duas são necessárias:

1. **Quem opera o servidor**: acrescente um bloco `ai` ao arquivo de configuração do servidor do time, com `"enabled": true` e pelo menos um provedor. As chaves são citadas pelo nome de uma variável de ambiente, nunca escritas no arquivo. Veja todas as opções em [configuração](../CONFIG.md#ai-server-config-only). O `mitoshi.yaml` de um repositório nunca consegue ligar isso.
2. **A organização**: um administrador liga a organização em **Settings, Assistant** (a aba só aparece para administradores) ou por `PUT /api/admin/ai`. Ele escolhe o provedor e o modelo da lista de quem opera o servidor, os tipos de dado que podem sair da rede para um provedor externo, orçamentos diários menores, por quantos dias as conversas ficam guardadas e se o registro de auditoria guarda só os hashes ou o texto sem os segredos. A aba também mostra o que quem opera configurou: os provedores e se cada um é privado, o modelo do início, os orçamentos e os limites por resposta. Dois administradores salvando ao mesmo tempo não apagam a mudança um do outro: o segundo é recusado e precisa recarregar. Um administrador de várias organizações edita a que está escolhida na barra de organizações.

Para desligar, tire o bloco `ai` ou ponha `"enabled": false`; os provedores então nunca são montados.

```json
{
  "ai": {
    "enabled": true,
    "providers": [
      { "id": "anthropic", "kind": "anthropic", "locality": "external", "api_key_env": "ANTHROPIC_API_KEY", "models": ["claude-sonnet-5-5", "claude-haiku-5-5"] }
    ],
    "default": { "provider": "anthropic", "model": "claude-sonnet-5-5", "fast_model": "claude-haiku-5-5" }
  }
}
```

Para uma instalação sem acesso à internet, use `"kind": "openai_compat"` com `"locality": "private"` e o `base_url` do seu servidor local.

## API de conversa

O assistente responde em `POST /api/assistant/chat` e envia eventos `mitoshi.chat/1` à medida que escreve. Ela só existe enquanto as duas chaves acima estão ligadas; com a de quem opera desligada, ou para uma organização que não ligou, todas as rotas do assistente respondem `404`.

```json
{ "message": "why is the build slow?", "context": { "repo": "acme/web", "run_id": 123, "attempt": 1 } }
```

A primeira mensagem de uma conversa precisa de `context.repo`; o dono dele vira a organização da conversa, e toda chamada de ferramenta que vem depois tem de ficar dentro dela. Envie `conversation_id` para continuar; vale o contexto guardado, e o do pedido é ignorado. `context` só tem identificadores (`repo`, `run_id`, `attempt`, `job`, `pr`).

| Evento | Dados |
| --- | --- |
| `start` | `{schema, conversation_id, turn_id, model}` |
| `delta` | `{delta}`: um pedaço do texto da resposta |
| `tool_call` | `{call_id, tool, input}` |
| `tool_result` | `{call_id, tool, kind?, data}`, ou `{call_id, tool, kind?, ref}` quando o resultado passa de 16 KB, ou `{call_id, tool, error}` com `not_found`, `invalid_input`, `tool_error` ou `limit` |
| `usage` | `{input, output, cache_read, cost_micro_usd}`, somado na resposta inteira |
| `done` | `{stop_reason, conversation_id, usage}`; `stop_reason` é `end_turn`, `max_tokens`, `refusal` ou `tool_limit` |
| `error` | `{code}`: `budget_exceeded`, `provider_unavailable`, `interrupted`, `timeout`, `policy` ou `internal` |

Um `ref` é um caminho REST com a consulta (por exemplo `/api/trends` com `repo`) que o navegador busca com a própria sessão, então a checagem de permissão roda de novo. Um comentário `: ping` chega a cada 15 segundos. Fechar a conexão cancela a resposta e a guarda como interrompida.

As outras rotas, todas só para a pessoa conectada que é dona da conversa: `GET /api/assistant/conversations`, `GET /api/assistant/conversations/{id}` e `DELETE /api/assistant/conversations/{id}`. Outra pessoa da mesma organização recebe `404` para a sua conversa.

## O que é garantido em cada resposta

- Cada chamada de ferramenta roda com a sessão de quem perguntou, a lista de repositórios permitidos e a permissão ao vivo no GitHub. Um repositório de outra organização, em um argumento ou no endereço de uma execução, responde `not found` e nunca é lido.
- Só são oferecidas ferramentas de leitura dos tipos de dado que você marcou. Quando você não muda nada, são no máximo 8 chamadas de ferramenta e 120 segundos por resposta, um limite de tokens de saída, nenhuma chamada igual repetida e duas respostas ativas por pessoa.
- A sua mensagem e cada resultado de ferramenta perdem os segredos antes de o provedor vê-los; a conversa guardada tem esse texto já sem eles. A saída das ferramentas vai no envelope de dados em que não se confia e nunca chega às instruções do sistema.
- Os links em uma resposta só ficam quando uma ferramenta os devolveu; qualquer outro endereço vira `[link removed]`.
- Cada resposta escreve `ai.turn` (provedor, modelo, número de tokens e os hashes SHA-256 do pedido e da resposta), `ai.denied` e `ai.budget` nas recusas, e cada chamada de ferramenta escreve `mcp.tool_call` e `mcp.read` com `via=assistant conv=<id>`. Apagar uma conversa escreve `ai.conversation.delete`.
- As conversas ficam guardadas pelo prazo da organização (30 dias no início), e uma limpeza roda a cada hora.
