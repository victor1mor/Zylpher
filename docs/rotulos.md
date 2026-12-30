# Rótulos comerciais no canal vinculado

Use uma sessão `WORKING` autenticada pela chave da API. Todos os caminhos
partem de `/sessions/{name}`. A operação exige suporte a rótulos comerciais
na conta e chaves de sincronização disponíveis no vínculo.

| Método e caminho | Uso |
| --- | --- |
| `GET /labels` | Consulta `id`, `name`, `color` e `revision` de cada rótulo observado. |
| `PATCH /labels/{label}` | Envie `{"revision":"valor_observado","name":"Resolvidos"}` para renomear. A cor é preservada. |
| `PUT /labels/{label}/chats/{jid}` | Envie `{"revision":"valor_observado","labeled":true}` para associar a uma conversa individual ou grupo. |
| `PUT /labels/{label}/chats/{jid}/messages/{id}` | Envie o mesmo corpo para uma mensagem recebida em conversa individual. |

Copie `{label}` e `revision` da consulta na própria sessão. Para remover uma
associação, use `labeled: false`. O rótulo continua existindo. A API não
cria nem exclui rótulos. Ela rejeita campos desconhecidos e aceita nomes
de 1 a 64 caracteres, sem caracteres de controle.

## Origem e limites

A lista em memória acompanha as alterações de rótulo que o WhatsApp
entrega ao vínculo. Ela começa vazia ao iniciar o processo e ao refazer o
pareamento. Rótulos predefinidos, imutáveis ou inativos e listas especiais,
incluindo favoritos, ficam de fora. Uma lista vazia pode indicar ausência
de eventos. O motor não solicita uma sincronização completa do aparelho.

O identificador da revisão muda quando o rótulo muda. Uma revisão antiga
ou um rótulo desconhecido retornam `409`. A renomeação invalida a revisão
até a próxima observação do vínculo, inclusive em caso de falha ambígua.
O HTTP `204` indica que o comando terminou sem erro no adaptador. Confirme
o resultado no aplicativo. O HTTP `502` indica falha ou resposta inconclusiva.
Confira o estado no WhatsApp antes de repetir.

Para mensagens, use o ID e o JID da mesma conversa privada recebida.
O construtor de associação do adaptador não recebe autor ou direção da
mensagem. O motor bloqueia o destino de grupo nessa operação. A API
não verifica se o ID informado existe na conversa.

## Verificação local

A prova usa objetos de sincronização, sessões locais e um servidor de
WhatsApp simulado. A confirmação em conta comercial continua pendente.

```sh
go test -count=1 -run '^TestLabel' ./internal/api ./internal/engine
```
