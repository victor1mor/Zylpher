# Canais e comunidades em sessões vinculadas

As operações usam a chave da API e uma sessão `WORKING` do WhatsApp
vinculado por QR. Todas as rotas abaixo começam com `/sessions/{name}`.
A sessão Cloud não oferece estas operações.

## Canais

| Método e caminho | Efeito |
| --- | --- |
| `GET /channels` | Lista os canais seguidos. |
| `POST /channels` | Cria canal com `name` e `description` opcional. |
| `POST /channels/preview` | Consulta pelo campo `invite`, com o código ou o endereço `https://whatsapp.com/channel/…`. |
| `GET /channels/{channel}` | Mostra estado, nome, descrição, número de seguidores e papel da conta quando disponível. |
| `PUT /channels/{channel}/follow` | Segue o canal. |
| `DELETE /channels/{channel}/follow` | Deixa de seguir como assinante. |
| `PATCH /channels/{channel}/mute` | Define `muted` como `true` ou `false`. |
| `GET /channels/{channel}/messages` | Consulta publicações recentes. Use `before` para buscar as anteriores. |
| `GET /channels/{channel}/updates` | Consulta contadores de visualizações, encaminhamentos e reações. Use `after` para avançar. |
| `POST /channels/{channel}/messages` | Publica `text` para o público do canal. |
| `PATCH /channels/{channel}/messages/{id}` | Edita o texto da publicação com `text`. |
| `DELETE /channels/{channel}/messages/{id}` | Solicita a remoção da publicação. |
| `POST /channels/{channel}/messages/{serverId}/reaction` | Recebe `emoji`. A string vazia retira a reação. |
| `POST /channels/{channel}/messages/{serverId}/view` | Registra uma visualização no contador. |

Use o `jid` da consulta no parâmetro `channel`. O canal precisa terminar
em `@newsletter`. A edição e a exclusão usam o campo textual `id`. Reação,
visualização e paginação usam o campo numérico `server_id`. O parâmetro
`limit` aceita de 1 a 100 e vale 25 por padrão. A consulta não registra
visualização automaticamente.

Tanto `messages` quanto `updates` preservam o campo `type` informado pelo
canal. A resposta traz `text` para texto direto. Se a publicação incluir um
anexo reconhecido, `media_kind` identifica `image`, `video`, `audio`,
`document` ou `sticker`. O campo `caption` contém a legenda disponível de
imagem, vídeo ou documento. Um retorno limitado a contadores omite esses
campos de conteúdo.

A leitura dispensa o download do anexo. O serviço omite chaves, nomes de
arquivo e caminhos de download. Também omite texto, tipo de mídia e legenda
de mensagens temporárias, de visualização única ou com conteúdo oculto.

O texto de um canal pode ser público. A API exige estado ativo e papel
atual de proprietário ou administrador antes de publicar, editar ou
remover. O serviço não aceita termos de uso em nome do titular. Se a criação
depender desse aceite, faça a leitura e a decisão no aplicativo oficial.
Os limites locais de criação são 100 caracteres no nome e 2.048 na descrição.

A consulta por convite usa o método público do
[cliente whatsmeow](https://pkg.go.dev/go.mau.fi/whatsmeow#Client.GetNewsletterInfoWithInvite).
A descoberta global por país, a administração de papéis, os planos de
assinatura e promoção, as enquetes nativas e a publicação de mídia ainda
não estão cobertos. As atualizações são consultadas sob demanda.
Não há assinatura contínua de eventos do canal.
A versão de `whatsmeow` em [go.mod](../go.mod) ainda recusa respostas
MEX no formato Argo. Nessa situação, a consulta de papéis pode falhar
com `502` e a publicação fica bloqueada.

## Comunidades

| Método e caminho | Efeito |
| --- | --- |
| `GET /communities` | Lista apenas as comunidades de que a sessão participa. |
| `POST /communities` | Cria uma comunidade com `name`, sem incluir contatos. |
| `GET /communities/{community}` | Mostra descrição, confirmação de administração e subgrupos. `announcements=true` identifica o grupo de anúncios. |
| `POST /communities/{community}/groups` | Cria um subgrupo com `name` na comunidade. |
| `PUT /communities/{community}/groups/{child}` | Vincula um grupo comum existente. |
| `DELETE /communities/{community}/groups/{child}` | Retira o vínculo sem excluir o grupo. |

Use os identificadores `@g.us` retornados pela listagem. O nome de criação
aceita até 25 caracteres. A criação usa os modos administrativos para
adicionar membros e compartilhar histórico nos subgrupos. O WhatsApp cria
o grupo de anúncios ao criar a comunidade. Consulte a relação de
[subgrupos](https://pkg.go.dev/go.mau.fi/whatsmeow#Client.GetSubGroups)
antes de escolher qualquer destino.

Na consulta da comunidade, `admin_confirmed=true` indica que a conta
vinculada foi identificada como proprietária ou administradora. O valor
`false` também cobre uma resposta sem dados suficientes. As alterações
consultam novamente as permissões. O vínculo exige confirmação do papel
de administração nos dois grupos.
A API recusa subgrupos de outra comunidade e protege o grupo de anúncios
contra desvinculação. Para remover um vínculo, exige que a lista identifique
o grupo de anúncios e o subgrupo comum, e que o próprio subgrupo confirme
a mesma comunidade. Não transfere membros entre grupos.

Para permissões, convites e mensagens, use as rotas existentes de grupo
com o identificador do destino. A possibilidade de enviar ou responder a
anúncios depende das regras do grupo e ainda exige confirmação no WhatsApp.
A API não distribui texto automaticamente para todos os subgrupos.

## Falhas e validação

`400` indica parâmetros inválidos. `403` indica falta de permissão.
`404` cobre sessão ou grupo não encontrado. `409` indica sessão indisponível
ou vínculo incompatível. `501` indica um motor sem suporte. Após `502` ou
`504`, confira o estado no aplicativo antes de repetir qualquer alteração.
Uma resposta `204` confirma que a solicitação saiu pelo cliente.
Uma reação ou visualização ainda pode depender do processamento remoto.

Execute `go test -run '^TestSocial' ./internal/api ./internal/engine`.
A prova local cobre as vinte rotas com operações simuladas, rejeição de
destino incompatível, papéis e limites. Outra prova usa o cliente real de
`whatsmeow` com servidor simulado. Ela confirma o bloqueio de alterações
sem administração comprovada e de publicação sem dados do canal.

Os [testes do protocolo](../internal/engine/social_test.go) conferem
`messages` e `updates` com uma página sintética de 14 itens em cada consulta.
Incluem cinco tipos de mídia, documentos com legenda, conteúdo protegido e
uma atualização sem corpo. Antes da correção a consulta omitia as legendas
e devolvia um texto marcado para visualização única. A prova da comunidade
consulta primeiro a conta proprietária e depois uma resposta sem indicação
de administração. A segunda consulta precisa devolver `admin_confirmed=false`.

As verificações de ponta a ponta requerem contas autorizadas com canal e
comunidade de teste. Nenhuma operação de publicação real integra essa prova.
