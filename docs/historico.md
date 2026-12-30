# Histórico opcional de conversas

O canal vinculado por QR mantém os registros no SQLite do aparelho. Cada
consulta exige autenticação e uma sessão em estado `WORKING`. A Cloud não
usa este catálogo.

## Configuração

| Variável | Efeito |
| --- | --- |
| `ZYLPHER_HISTORY_ENABLED=true` | Grava textos recebidos, reconhece revogações identificáveis e permite contagem local e fixação. É o requisito para as demais opções. |
| `ZYLPHER_HISTORY_EXTENDED=true` | Inclui mensagens próprias, tipos de mídia e de outros formatos e edições de texto. |
| `ZYLPHER_HISTORY_SYNC_ENABLED=true` | Importa os lotes iniciais e recentes recebidos do WhatsApp. Não solicita o arquivo completo da conta. |
| `ZYLPHER_HISTORY_TTL` | Define a retenção. Use, por exemplo, `720h` para 30 dias. O mínimo ativo é uma hora. Zero desliga o expurgo por idade. |

Configure antes de iniciar o motor. A ampliação fica desligada por padrão.
Ao desligá-la novamente, a consulta volta a exibir somente os textos recebidos.
Os dados já gravados continuam no SQLite até o expurgo ou a remoção dos dados
da sessão. Proteja o diretório e os backups. Uma versão antiga do programa
pode ler as novas linhas sem distinguir a direção. Não reutilize esse banco
com uma versão anterior sem avaliar o conteúdo.

## Consultar e exportar

Use `GET /sessions/{name}/chats/{jid}/messages` com o JID da conversa da
própria sessão. A resposta JSON traz `items` do mais recente ao mais antigo,
com até 50 resultados. Repita o pedido com `cursor` igual ao `next_cursor`
recebido até que esse campo deixe de aparecer. Repita sempre os mesmos filtros.

- `from` inclui o instante inicial. `to` exclui o instante final. Ambos usam RFC 3339.
- `search` procura um trecho literal de até 128 caracteres. A busca distingue acentos e maiúsculas. Evite registrar a URL em logs quando houver dados privados.
- `local_pinned=true` limita a consulta às [mensagens fixadas na Zylpher](conversas.md#preferências-locais-da-zylpher). Combina com busca e período. Cada item fixado traz `local_pinned=true`. O cursor exige os mesmos filtros e a alteração das fixações pode mudar as páginas seguintes.
- `download=true` baixa a página em `historico.json`. O arquivo inclui o cursor para a próxima página. A consulta usa `Cache-Control: no-store`.

`from_me=true` identifica a conta vinculada. `edited=true` indica uma edição
aplicada ao texto original. Para itens com `kind`, o campo `text` fica vazio.
O histórico registra o tipo e os identificadores. Não copia bytes de
arquivos, legendas, cartões, coordenadas ou opções de enquete. O armazenamento
de anexos e a apuração de enquetes têm controles próprios.

Uma mídia recebida ao vivo pode trazer `media_id` e `media_sha256` após
gravação bem-sucedida pelo fluxo de anexos. Baixe o arquivo em
`GET /sessions/{name}/media/{id}` na mesma sessão e compare o SHA-256 dos
bytes com `media_sha256` antes de abrir. Um ID reutilizado pode apontar
para outro conteúdo. O anexo pode vencer antes do histórico. A revogação
reconhecida limpa o vínculo do item e sua fixação, sem apagar o arquivo
no armazenamento independente de mídia.

## Pedir mensagens anteriores

Com histórico e sincronização habilitados, envie um POST sem corpo para
`/sessions/{name}/chats/{jid}/history/request`. O motor pede ao aparelho
principal um lote de até 50 mensagens anteriores à mais antiga visível no
histórico da conversa. O último critério de ordenação é o ID.
Para evitar pedir dados após uma troca de sessão, envie `If-Match` com
o valor de `updated_at` entre aspas duplas. Recarregue a sessão se receber 412.

O HTTP 202 informa `request_id`, `limit` e `status=requested`. O aparelho
ainda pode recusar ou nunca enviar os dados. Consulte o histórico novamente
para conferir a chegada. Uma sessão permite um pedido ativo por vez. Ele
vence em dois minutos e é esquecido ao reiniciar. Sem uma mensagem local
para iniciar o pedido ou com prazo temporário ativo ou incerto, a API
responde 409.

O motor só aceita um lote dirigido à mesma conversa e ao mesmo vínculo.
O ID de origem da notificação precisa coincidir com o recibo do pedido.
Um lote com acesso negado, mais de uma conversa, mais de 50 registros ou
datas a partir do mesmo segundo da mensagem de referência é ignorado. O
filtro de retenção e as proteções de conteúdo também valem nesta importação.
Versões que omitam o ID de origem ou devolvam mensagens no mesmo segundo
podem impedir a paginação.

Na prova local, o servidor sintético não confirmou o envio entre aparelhos.
O teste de protocolo verifica a solicitação produzida pelo `whatsmeow` e
simula o tempo esgotado e o aceite do transporte. A prova de importação
injeta notificações locais correspondentes e divergentes. A compatibilidade
com um aparelho físico ainda requer validação.

## Limites

O histórico usa a conta, a conversa, o autor e o ID da mensagem.
A edição exige um registro anterior. A revogação limpa o conteúdo, oculta o
item e deixa um marcador mesmo que a mensagem ainda não tenha chegado.
Enquanto retido, o marcador impede que o recebimento ou a sincronização
restaurem o conteúdo. A retenção do marcador usa a data da mensagem original
quando disponível. Se a revogação chegou primeiro, vale o instante da
revogação. Repetições não prorrogam esse prazo.

A sincronização aceita uma revogação com autor e alvo identificáveis no
mesmo chat. A troca entre LID e telefone pode impedir essa associação.
Revogações por um administrador em nome de outro autor ficam fora desse
tratamento. Apagar o conteúdo no histórico local não apaga
cópias em backups, webhooks, exportações ou outros aparelhos.

O motor ignora mensagens identificadas como temporárias ou de visualização
única. Se o canal não informar a proteção nem houver registro de prazo, o
motor não consegue deduzi-la. O histórico da mídia enviada em HD registra
o resultado final confirmado. Não registra uma entrega parcial como completa.

A gravação local ocorre em segundo plano, em ordem de observação na sessão.
Uma resposta de envio bem-sucedido não confirma essa gravação. O encerramento
normal aguarda os trabalhos em curso. Uma interrupção brusca ou falha de
SQLite pode perder os últimos registros. O expurgo por idade usa o instante
original e roda nas sessões abertas. Não há garantia de uma remoção no
segundo exato do prazo.
