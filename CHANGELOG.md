# Changelog do Zylpher

## v1.5.0 (30/12/2026)

### Novidades

- A API preserva as 100 operações da v1.4.0 e acrescenta [seis operações](docs/cobertura.md#as-seis-operações-da-v150). O cliente Go e o OpenAPI acompanham a versão.
- Favoritos, listas, alertas, contagens e fixações locais por conversa. O painel permite combinar os filtros, navegar com teclado e pesquisar o histórico paginado.
- Tipo e legenda de mídia nas consultas de canais e confirmação do papel de administrador em comunidades. Transcrição local com Whisper opcional.

### Correções

- O painel bloqueia downloads de histórico após troca de vínculo e mantém alertas na aba se o navegador recusar notificações.
- Identificadores de dispositivo impróprios na lista de bloqueios geram erro. As consultas de canais omitem conteúdo protegido.
- A entrega confirmada pode ser baixada no encerramento normal. No Chatwoot, a verificação sobrevive à reabertura da base e a resposta aguarda uma origem confirmada.
- [Provas e limites](docs/provas/validacao-local.md) incluem Chatwoot CE, RabbitMQ, Kafka, controles do painel e o roteiro para dois aparelhos. Permanecem pendentes as provas em aparelhos e contas externas.

## v1.4.0 (30/12/2026)

### Novidades

- A API passa de 47 para 100 operações autenticadas. O [cliente Go](client) acompanha o [contrato OpenAPI](openapi.json).
- O [painel Aurea](docs/painel.md) permite gerenciar sessões, ver o QR, acompanhar filas, consultar contatos e conversar com envio de texto e arquivos.
- A [Cloud](docs/cloud-entrada.md) recebe eventos assinados e oferece texto, mídia e templates. O [receptor](docs/integracoes.md) ganha integrações opcionais com Chatwoot, Typebot, Dify, OpenAI e transcrição.
- A fila distribui eventos para [HTTP, Socket.IO, RabbitMQ, SQS e Kafka](docs/destinos.md). O [armazenamento de mídia](docs/armazenamento.md) aceita disco, S3 e MinIO.
- Novas operações para conversas, contatos, perfil, privacidade, grupos, canais, comunidades, rótulos comerciais e recusa de chamada.
- O [histórico ampliado opcional](docs/historico.md) inclui direção, edições, revogações, tipos de mídia, busca e exportação paginada.

### Correções e atualização

- A recuperação da fila preserva atividades anteriores a um horário inválido. A pausa continua em 32 ms após lotes incompletos. O catálogo prepara conexões de leitura antes do tráfego.
- O painel impede envios em abas que pertencem a uma versão anterior da sessão. O receptor confere o aparelho de origem antes da resposta automática.
- Antes de atualizar, preserve uma cópia consistente dos dados. Confira as [orientações de migração e os limites de validação](docs/entrega-local.md#antes-de-ativar). O painel acompanha o código-fonte e requer Node.js 24.

## v1.3.1 (29/12/2026)

### Correções

- Grupos com mensagens temporárias desligadas podem informar o prazo
  `expiration="0"`. A consulta do grupo e o envio de texto e mídia agora
  aceitam esse valor. Antes, essas operações podiam retornar HTTP 502.
- Se o grupo informar um prazo inválido ou omitir o valor no elemento
  `ephemeral`, o envio continua bloqueado. O log indica o motivo da falha
  sem expor o identificador do grupo nem o valor recebido.
- Uma sessão lenta não bloqueia o início, a consulta ou a parada das demais.
  O motor registra a atividade dos envios confirmados em uma fila local até
  atualizar o catálogo de conversas, inclusive após reiniciar.
- Uma sessão que estava ativa agora volta sozinha quando a rede volta, mesmo
  que o programa tenha subido sem rede. Antes, ela virava `FAILED` na primeira
  tentativa e só voltava com um `start` manual.
- Enquanto não conecta, a sessão fica em `STARTING`. Quando o programa sobe e
  a conexão não abre, ele tenta de novo depois de 2, 4, 8, 16 e 32 segundos, e
  então a cada minuto.
- Com o programa já no ar, quem tenta primeiro é o whatsmeow. Se a sessão
  seguir sem conexão, o Zylpher assume as tentativas depois de um a dois
  minutos, com a mesma espera de até um minuto entre elas.
- A cada 30 segundos o programa confere sozinho as sessões pareadas e ativas, e
  corrige o estado gravado. Antes, uma falha ao gravar `sessions.json`, avisos
  fora de ordem ou uma troca de conexão pedida pelo WhatsApp que falhava podiam
  deixar a sessão presa em `STARTING`, sem enviar, até alguém agir.
- Consultar uma sessão já pareada não apaga mais o estado dela. Durante uma
  queda ela continua `STARTING`, e uma sessão em `FAILED` continua `FAILED`.
  Antes, a consulta podia responder `WORKING` com a rede fora, ou gravar
  `STOPPED`, e a sessão não voltava no próximo início. No pareamento nada
  mudou: quando o QR vence, é a consulta que grava `STOPPED`.
- Aparelho desvinculado ou desconexão permanente encerra as tentativas e a
  sessão vira `FAILED`. `stop` e o encerramento do programa cancelam as
  tentativas sem esperar uma conexão que não responde. O `logout` também as
  cancela, mas precisa falar com o WhatsApp: durante uma queda, ele espera a
  conexão por até 30 segundos e falha.
- Se o aparelho foi desvinculado no celular, um novo `start` sozinho falha. Peça
  `logout` e depois `start` para parear de novo. Reiniciar o programa e pedir
  `start` também serve.
- Um envio que espera a confirmação quando a conexão cai é repetido, como a
  mesma mensagem, se a conexão voltar em até 5 segundos. Se não voltar, o
  pedido falha. Se é o WhatsApp que pede a troca de conexão (código 515), o
  pedido pode falhar na hora. Nos dois casos a mensagem pode ter chegado:
  confira antes de enviar de novo.
- A API abre sem esperar a reconexão. Por isso, ao reiniciar, uma sessão ativa
  aparece em `STARTING` até conectar e envia os eventos `session.status` de
  `STARTING` e `WORKING`. O formato da API e dos webhooks não mudou.
- Uma sessão que a versão anterior já deixou em `FAILED` ou `STOPPED` precisa
  de um `start` manual, uma única vez.

## v1.3.0 — 16/12/2026

### Alterações incompatíveis

- A API HTTP agora usa `127.0.0.1:7360` como endereço padrão. Atualize
  clientes e serviços que dependiam da porta `8080`. O endereço
  continua configurável por `ZYLPHER_ADDR`.
- O receptor de webhooks agora escuta em `127.0.0.1:7361`. Instalações
  que apontavam para o receptor na porta `18441` precisam atualizar
  `ZYLPHER_WEBHOOK_URL` para `http://127.0.0.1:7361/webhook`.
- Enviar para um número sem conta no WhatsApp agora retorna
  `422 recipient_not_on_whatsapp`, e não mais `500 internal_error`. Vale
  para texto, mídia, álbum, localização, contato, enquete, voto, Status e
  mensagens temporárias. O caso comum é um celular brasileiro cadastrado
  sem o nono dígito e chamado com ele: tente o número sem o `9`.

### Correções

- Toda resposta `5xx` agora gera uma linha no log, com método, rota,
  sessão, código e a causa do erro. Números de telefone e JIDs aparecem
  só com os quatro últimos dígitos. Antes, um `500` não deixava rastro com
  `ZYLPHER_LOG_LEVEL=info`.
