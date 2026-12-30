# Entrada da WhatsApp Cloud API

O caminho público é `/cloud/webhook`. O restante da API continua atrás da
chave da Zylpher. Ative a entrada somente em uma sessão Cloud configurada
e com pelo menos um destino de eventos ativo.

## Configuração

Defina estas variáveis no ambiente privado do motor.

| Variável | Uso |
| --- | --- |
| `ZYLPHER_CLOUD_SESSION` | Nome exclusivo da sessão Cloud. |
| `ZYLPHER_CLOUD_GRAPH_VERSION` | Versão da Graph API usada pela aplicação. |
| `ZYLPHER_CLOUD_PHONE_NUMBER_ID` | ID do número comercial na Meta. |
| `ZYLPHER_CLOUD_ACCESS_TOKEN` | Token para a Graph API e para baixar mídia. |
| `ZYLPHER_CLOUD_APP_SECRET` | Segredo do aplicativo, usado na assinatura dos eventos. |
| `ZYLPHER_CLOUD_VERIFY_TOKEN` | Valor de verificação escolhido para cadastrar o callback. |

Sem as duas últimas variáveis, a entrada fica desativada. Com uma só,
a configuração falha. Use valores distintos. Nenhum deles substitui o
`ZYLPHER_WEBHOOK_SECRET` que assina a saída para o receptor local.

Publique somente o caminho exato no proxy HTTPS. Preserve o corpo original,
o cabeçalho `X-Hub-Signature-256` e os parâmetros da consulta. Desative o
registro da consulta e do corpo nesse caminho. No painel da Meta, cadastre
o endereço HTTPS do callback e o valor de `ZYLPHER_CLOUD_VERIFY_TOKEN`.
Assine o campo `messages`. Consulte o [guia de webhooks da Meta](https://developers.facebook.com/docs/graph-api/webhooks/getting-started/).

O GET de inscrição exige `hub.mode=subscribe`, `hub.verify_token` e
`hub.challenge`. Com o token correto, o servidor devolve o desafio como
texto puro. O POST exige `X-Hub-Signature-256` com `sha256=` e o HMAC-SHA256
hexadecimal do corpo bruto, usando o segredo do aplicativo.

| HTTP | Resultado |
| --- | --- |
| 200 | Desafio aceito ou lote tratado. |
| 400 | Corpo ou evento conhecido inválido, inclusive chaves ambíguas. |
| 401 | Assinatura ausente ou inválida. |
| 403 | Falha na verificação do GET ou lote de outra conta. |
| 405 | Método diferente de GET e POST. |
| 413 | Corpo acima de 3 MiB ou lote acima do limite de 1.000 eventos. |
| 503 | Falha na consulta, integridade, gravação ou envio à fila, ou capacidade de download ocupada. |

## Mensagens e recibos

Exemplo de corpo sintético para uma sessão com `phone_number_id` igual a
`7`. O POST real precisa da assinatura desse corpo.

```json
{
  "object": "whatsapp_business_account",
  "entry": [{
    "changes": [{
      "field": "messages",
      "value": {
        "messaging_product": "whatsapp",
        "metadata": {"phone_number_id": "7"},
        "messages": [{
          "from_user_id": "XX.fixture",
          "id": "wamid.in",
          "timestamp": "10",
          "type": "text",
          "text": {"body": "oi"}
        }],
        "statuses": [{
          "id": "wamid.out",
          "recipient_user_id": "XX.fixture",
          "timestamp": "11",
          "status": "delivered"
        }]
      }
    }]
  }]
}
```

O primeiro evento local é `message.received` com ID `wamid.in`.
O campo `payload.from` contém o número, quando informado, ou o ID comercial
do usuário. `payload.to` é o ID do número comercial configurado.
A entrada aceita texto, reação, localização fixa, imagem, vídeo, áudio,
documento e figurinha. Uma citação pode identificar a mensagem de origem
sem disponibilizar o texto citado.

O segundo evento é `message.status` com ID `wamid.out:delivered`.
`payload.id` conserva o ID original para correlação. `payload.status`
distingue `sent`, `delivered`, `read`, `played` e `failed`. O receptor
também reconhece `deleted`. A falha pode trazer `payload.error_codes`.
O motor omite os textos livres de diagnóstico do provedor.

Use o [contrato de mensagens](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/reference/messages)
e a [referência de recibos](https://developers.facebook.com/documentation/business-messaging/whatsapp/webhooks/reference/messages/status)
para conferir os campos. Um aceite no envio não comprova a entrega.
O envio pela sessão Cloud permanece limitado aos destinos aceitos pela
rota de saída. Receber um ID comercial sem telefone não libera o envio
para esse identificador.

## Mídia e privacidade

O motor ignora URLs fornecidas pela mensagem. Consulta a Graph API pelo
ID de mídia, incluindo `phone_number_id`. Exige correspondência de ID,
tipo e SHA-256 e usa somente o endereço HTTPS de
`lookaside.fbsbx.com/whatsapp_business/attachments/`. Não segue
redirecionamentos. Confere o tamanho e o hash dos bytes antes de gravar
no armazenamento configurado. Consulte a [referência de mídia da Meta](https://developers.facebook.com/documentation/business-messaging/whatsapp/business-phone-numbers/media/).

O ID local é `cloud_` seguido do SHA-256 hexadecimal do ID da mensagem.
O consumidor pode baixar ou excluir o arquivo pelas rotas autenticadas
`GET` e `DELETE /sessions/{name}/media/{id}`. Uma mídia acima do limite
configurado gera `media_error=too_large` sem download. Marcas reconhecidas
de visualização única ou duração temporária preservam somente metadados,
sem texto, legenda nem anexo. A presença da marca já ativa a proteção.

A entrada cobre conversas individuais. Grupos identificados por `group_id`,
tipos sem suporte e mudanças de outros campos não geram eventos.
A assinatura e o número de todo o lote são conferidos antes da primeira
entrega.

## Reenvio de um lote

Se uma mensagem falhar, a Meta pode reenviar o lote inteiro após o `503`.
O motor confirma cada evento na mesma transação SQLite que grava as cópias
em todos os destinos da fila. No reenvio, só os eventos ainda sem confirmação
entram na fila. Uma falha de gravação preserva a possibilidade de tentar de novo.

O recibo contém apenas o SHA-256 da combinação de sessão, `phone_number_id`,
tipo e ID do evento. Nos estados de entrega, o ID inclui o estado.
Assim, `delivered` e `read` da mesma mensagem geram eventos distintos.
O recibo continua no banco da fila após a entrega, o reinício e a exclusão da
mídia. Reenviar um evento confirmado não restaura um arquivo excluído ou expirado.
Se a fila falhar depois de salvar o arquivo, o motor pode reutilizar a cópia
íntegra sem estender sua retenção.

Cada evento distinto ocupa uma entrada de 32 bytes mais o custo do SQLite.
Os recibos ficam no banco enquanto ele for mantido. Um banco novo ou restaurado
sem esses registros não reconhece entregas anteriores. O envio HTTP direto,
sem fila persistente, usado em testes, também não mantém recibos.

O destino ainda deve tratar repetições pela sessão, tipo e ID. A entrega da
fila pode ser repetida se a resposta do receptor se perder.

## Validação

Execute `go test -count=1 ./internal/cloud ./internal/webhook`. O teste usa transporte simulado,
armazenamento temporário e dados fictícios. A prova real ainda exige uma
assinatura de webhook na Meta, conversa autorizada e recebimento confirmado
pelo destinatário.
