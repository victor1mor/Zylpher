# Administração de grupos

Ao enviar a foto do grupo, o motor recodifica o JPEG para descartar metadados e dados anexados. Confira a orientação antes do envio. A opção `history_sharing` em `POST /sessions/{name}/groups` aceita `admin_share` ou `all_member_share` (padrão do canal). A opção restringe quem pode compartilhar histórico e não envia o histórico a ninguém.

Use uma sessão WhatsApp Web em estado `WORKING` e o token da API.
Consulte `GET /sessions/{name}/groups` para obter o `jid` do grupo.
O WhatsApp verifica se a sessão pode executar cada ação.

## Alterar o grupo

As rotas da tabela começam com `/sessions/{name}/groups/{jid}`.
Uma alteração confirmada devolve `204` sem corpo.

| Método e caminho | Corpo ou resultado |
| --- | --- |
| `PATCH /name` | `{"name":"Equipe"}`. De 1 a 25 caracteres após aparar espaços. |
| `PATCH /description` | `{"description":"Avisos da equipe"}`. Até 2048 caracteres. Use `""` para limpar. |
| `PUT /photo` | Envie diretamente os bytes de um JPEG de até 4 MiB e 2048 pixels por dimensão. Use `Content-Type: image/jpeg` ou `application/octet-stream`. |
| `DELETE /photo` | Remove a foto. Uma imagem vazia no `PUT` é inválida. |
| `GET /permissions` | Retorna as permissões informadas pelo canal. |
| `PATCH /permissions` | `{"permission":"only_admins_can_send","enabled":true}`. Envie uma permissão por vez e informe `true` ou `false`. |
| `GET /requests` | Lista pedidos de entrada com `jid` e `requested_at` em UTC. |
| `PATCH /requests/{participant}` | Use o JID individual da listagem e envie `{"action":"approve"}` ou `{"action":"reject"}`. |
| `POST /leave` | A sessão sai do grupo. |

`only_admins_can_edit` restringe alterações das informações do grupo.
`only_admins_can_send` restringe envios de mensagens.
`only_admins_can_add` restringe adições de participantes e pode faltar na consulta se o canal omitir a configuração.
`join_approval_required` exige aprovação para entrar.

## Convites

O link de convite permite solicitar entrada no grupo. Trate-o como segredo.
Para obter o link atual, use `GET /sessions/{name}/groups/{jid}/invite`.
Para invalidá-lo e obter outro, use `POST /sessions/{name}/groups/{jid}/invite/revoke`.

Envie o link no campo JSON `link`, no formato `https://chat.whatsapp.com/<código>`.
Remova parâmetros de campanha, espaços e fragmentos antes de enviar.

- `POST /sessions/{name}/groups/invites/preview` retorna `jid` e `name` sem solicitar entrada.
- `POST /sessions/{name}/groups/invites/join` retorna o `jid` recebido pelo canal. A entrada ainda pode aguardar aprovação. Confirme a participação na listagem da sessão.

## Falhas e verificação

`400` indica dados inválidos. `403` indica operação vedada pelo canal.
`404` cobre recurso ausente, grupo inacessível ou convite revogado.
`409` indica conflito de estado e `413` indica foto grande demais.
Um motor sem suporte à administração responde `501`.
Se o canal responder sem confirmação suficiente, a API retorna `502`.
Confira o estado antes de repetir uma alteração.

Os testes usam um servidor WhatsApp local simulado e um provedor de foto em memória.
Não exigem conexão a contas.

```sh
go test ./internal/api ./internal/engine -run '^TestGroup(Photo|Administration)$' -count=1
```
