# Contatos, perfil e privacidade

Use o token da API e uma sessão WhatsApp Web em estado `WORKING`.
Todos os caminhos abaixo começam com `/sessions/{name}`.
Os dados pertencem à sessão indicada.

## Contatos

| Método e caminho | Uso |
| --- | --- |
| `GET /contacts` | Lista os contatos conhecidos pela sessão. |
| `POST /contacts/search` | Envie `{"query":"Equipe","limit":20}`. Busca uma parte do nome exibido ou do JID na mesma listagem. |
| `GET /contacts/{jid}` | Consulta os nomes disponíveis na agenda sincronizada e os identificadores correspondentes. |
| `GET /contacts/{jid}/profile` | Consulta o recado, o identificador da foto e o nome verificado visíveis à sessão. |
| `GET /contacts/{jid}/avatar` | Retorna o identificador da foto e uma URL HTTPS temporária, quando permitida. |
| `GET /contacts/{jid}/blocked` | Consulta se a conta vinculada bloqueou o contato. Retorna apenas `blocked`, sem os demais contatos. |
| `POST /contacts/qr/resolve` | Envie o campo JSON `link` com um link de QR de contato. Retorna o JID e o nome de perfil disponível. |

A busca aceita de 1 a 128 caracteres e ignora diferenças entre letras maiúsculas e minúsculas.
O limite padrão e máximo é 100. A busca preserva a ordem da listagem e percorre a agenda local.

Informe um JID individual com sufixo `@lid` ou `@s.whatsapp.net`.
O detalhe pode incluir `first_name`, `full_name`, `push_name` e `business_name`.
`phone_jid` e `lid` aparecem juntos quando o WhatsApp já forneceu a correspondência à sessão.
O motor não tenta descobrir números ocultos.

Para conferir [um bloqueio ou desbloqueio](conversas.md#ações), prefira o LID.
Se a lista contiver um LID sem telefone e a consulta por telefone não tiver
correspondência conhecida, o motor responde 409 em vez de afirmar que a conta
está desbloqueada. Um item malformado resulta em 502. A consulta não indica
se o outro contato bloqueou a sessão.

Os formatos aceitos para o QR de contato são `https://wa.me/qr/<código>` e `https://api.whatsapp.com/qr/<código>`.
Guarde o link e as URLs temporárias de foto em local privado.
As rotas novas devolvem `Cache-Control: no-store` em respostas de sucesso.

## Perfil comercial no vínculo

Use `GET /profile/business` para a própria conta e `GET /contacts/{jid}/business` para o contato individual. A resposta inclui `jid` e, quando disponíveis, endereço, e-mail, fuso horário, categorias e faixas de atendimento. Cada faixa preserva o dia, o modo e os horários fornecidos pelo canal. Não deduza que uma loja esteja fechada pela ausência de horários.

Para consultar um link comercial, use `POST /contacts/business/resolve` com `{"link":"https://wa.me/message/EXEMPLO"}`. A API também aceita o domínio `api.whatsapp.com`. O código tem de 1 a 128 letras ASCII, dígitos, hífens ou sublinhados. A consulta rejeita parâmetros na URL do link. O campo `draft` contém o rascunho sugerido, quando disponível. Consultar o link nunca envia o texto.

As três consultas usam `Cache-Control: no-store`. Perfil de outra conta ou link que resolve para grupo resulta em 502. O teste de protocolo usa servidor local e dados artificiais. A confirmação com uma conta comercial continua pendente. O canal Cloud tem configuração separada.

## Perfil da sessão

| Método e caminho | Uso |
| --- | --- |
| `GET /profile` | Consulta o próprio perfil com o nome sincronizado localmente e os dados recebidos do canal. |
| `GET /profile/avatar` | Consulta a URL temporária e o identificador da foto própria. |
| `GET /profile/qr` | Obtém o link de contato atual. O QR de pareamento continua em `GET /qr`. |
| `POST /profile/qr/revoke` | Sem corpo. Invalida o QR de contato atual e retorna o novo `link` após releitura. Não afeta o pareamento. |
| `PATCH /profile/name` | Envie `{"name":"Equipe"}`. O nome aceita de 1 a 25 caracteres após aparar espaços. |
| `PATCH /profile/about` | Envie `{"text":"Em atendimento","duration_seconds":86400}`. O recado aceita de 1 a 139 caracteres. A duração aceita de 1 a 604800 segundos. |
| `GET /privacy` | Consulta as regras de privacidade em vigor. Campos ausentes indicam que o canal não retornou o valor. |
| `PATCH /privacy` | Altera uma configuração e confirma o valor por nova consulta ao canal. |

As alterações de perfil se aplicam apenas à própria sessão.
O nome usa a sincronização de configurações do aparelho.
Para o recado, a API confirma o texto por releitura antes de responder `204`.
O canal não permite verificar a duração efetiva do recado nessa consulta.
Se receber `502`, consulte o estado antes de repetir a alteração.

A consulta de privacidade inclui os valores disponíveis para grupos, visto por último, recado, foto, confirmações de leitura, chamadas, presença, mensagens, proteção e figurinhas.

## Alterar preferências e revogar o QR

Para `PATCH /privacy` e `POST /profile/qr/revoke`, envie o cabeçalho
`If-Match` com o valor de `updated_at` da sessão entre aspas duplas.
Se a sessão mudou, a resposta é 412 e a operação não chega ao aparelho.
O cabeçalho protege a versão da sessão. Não impede mudanças simultâneas
no celular. Confira o estado antes de alterar. A revogação invalida
o link anterior e pode afetar cartões e impressos que o utilizem.

No PATCH envie um campo por vez, por exemplo
`{"setting":"read_receipts","value":"none"}`.

| `setting` | Valores aceitos em `value` |
| --- | --- |
| `group_add`, `last_seen`, `profile` | `all`, `contacts`, `none` |
| `read_receipts` | `all`, `none` |
| `online` | `all`, `match_last_seen` |
| `call_add` | `all`, `known` |
| `messages` | `all`, `contacts` |
| `stickers` | `contacts`, `none` |

A resposta HTTP 200 confirma `setting` e `value` na consulta da conta.
Para comprovar o que ficou visível a outra pessoa, ainda é preciso observar
uma segunda conta. A API recusa uma alteração se o estado consultado usar
uma lista de exceções ou um valor desconhecido. Audiência do Status, listas
de contatos e controles de segurança ficam fora dessa escrita.

Uma falha de confirmação pode ocorrer depois da mudança no canal.
Em caso de 502, consulte `GET /profile/qr` ou `GET /privacy` antes de repetir.

A versão usada do adaptador permite receber alterações da agenda.
Ela não oferece uma operação pronta para criar, editar ou remover um contato com confirmação sincronizada, nem para alterar a foto própria.
Essas operações permanecem indisponíveis.

## Verificação local

Os testes usam agenda temporária, sessões simuladas e respostas controladas.
Eles verificam separação entre sessões, correspondência LID e telefone, URLs de foto, validação de sessão e falhas do canal.

```sh
go test ./internal/api ./internal/engine -run '^TestContact' -count=1
```
