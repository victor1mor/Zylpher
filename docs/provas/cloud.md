# Cloud API com uma conversa de teste

O item 3 do [roadmap](../../ROADMAP.md) exige confirmação no aparelho, entrada assinada pela Meta e recibos associados ao envio. Este roteiro complementa a [configuração e os formatos do callback](../cloud-entrada.md) e as [rotas de envio](../../README.md#sessão-de-teste-da-whatsapp-business-cloud-api).

## Conferir sem conta

Na raiz do repositório, com as dependências Go disponíveis, rode os testes com transporte simulado.

```sh
go test -count=1 -p 1 -mod=readonly -v -run '^Test(Cloud.*|SendText|SendImageByID)$' ./internal/cloud ./internal/api
```

Nove testes passaram localmente. Cobrem [texto e imagem pelo adaptador](../../internal/cloud/sender_test.go), [texto e template de teste](../../internal/api/cloud_test.go), [upload e template personalizado](../../internal/api/cloud_media_test.go), [autenticação, entrada, recibos e mídia](../../internal/cloud/inbound_test.go) e [repetição de lote após falha](../../internal/cloud/inbound_receipt_test.go). A prova com a Meta continua pendente.

## Preparar a rodada externa

1. Confirme a liberação da conta e do remetente. Se o estado continuar `BLOCKED`, interrompa a rodada. Confirme também destinatário cadastrado, consentimento, orçamento e autorização para cada envio. Use dados sintéticos e desative integrações de resposta automática.
2. Use uma instância de teste, o [exemplo de ambiente](../../deploy/zylpher.env.example) e uma sessão Cloud com nome exclusivo. Verifique previamente o nome exato do canal. As rotas de texto e mídia também atendem sessões QR. Use a chave da Zylpher apenas na API local. Mantenha tokens e segredos fora dos comandos, registros e evidências.
3. Prepare o [receptor local](../../README.md#receptor-local-em-systemd) em diretório privado de teste. O [executável do receptor](../../cmd/zylpher-webhook-receiver/main.go) grava o corpo dos eventos em `events.db`. Confira HTTP 204 em `GET http://127.0.0.1:7361/ready`, destino local configurado, assinatura de saída e fila sem pendências anteriores.
4. Exponha somente o [callback HTTPS](../cloud-webhook.openapi.json). Confirme o desafio GET e a assinatura do campo `messages` para o remetente correto. Registre a hora UTC do início. A inscrição só estará comprovada de ponta a ponta depois que um POST genuíno produzir o evento esperado no receptor.

## Conferir cada etapa

Use o [cliente Go](../../client/client.gen.go) ou um cliente local com parâmetros privados. Os caminhos abaixo completam `POST /sessions/{name}/messages/`. Aguarde o resultado de cada etapa antes da próxima. Guarde o ID retornado apenas na sessão privada de conferência.

| Etapa | Ação autorizada | Evidência de aceite |
| --- | --- | --- |
| Template de teste | Em `template`, forneça apenas `to` com DDI. | HTTP 200 com `accepted` e ID. Confirmar `hello_world` em `en_US` no telefone e conferir o recibo correspondente. |
| Template personalizado | Em `template/custom`, use `to`, nome e idioma aprovados em `name` e `language` e, se exigidos, textos posicionais em `parameters`. | Confirmar o conteúdo e a ordem no telefone. Se não houver template aprovado para o teste, registre a pendência separadamente. |
| Retorno do aparelho | Responda pelo telefone autorizado com um marcador sintético exclusivo. | O receptor recebe `message.received` da sessão esperada com o marcador, origem e destino corretos. A resposta tem seu próprio ID. |
| Texto | Quando a conversa permitir texto livre, use `text` com `to` e `text`, sem `context`. | HTTP 200, `message.sent` com o mesmo ID, texto recebido no aparelho e recibo associado. |
| Mídia de saída | Em `media`, informe `to` e `kind` na consulta, tipo MIME em `Content-Type` e bytes no corpo. Use `file_name` apenas em documento. | Confira o ID final da mensagem, `message.sent`, recibo e abertura do arquivo no telefone. O upload isolado não completa a etapa. |
| Mídia de retorno | Envie pelo telefone um documento sintético conhecido. Consulte `GET /sessions/{name}/media/{id}` com `payload.media.id` recebido. | Verifique `message.received`, tipo, tamanho e SHA-256 dos bytes baixados contra `payload.media` e o documento original. Um `media_error` deixa a etapa incompleta. |

Repita a ida e a volta por tipo autorizado nos [limites da rota](../../README.md#mídia). Registre separadamente imagem, áudio, vídeo, documento e figurinha. Se o aplicativo converter o arquivo, compare o download com o hash do evento e registre a conversão. Use um documento sem conversão para provar igualdade com o original.

## Correlacionar entrega e falha

Nos templates, o retorno `accepted` fornece o ID a conferir. Essas rotas não emitem `message.sent`. Para texto e mídia, o estado local `sent` também representa aceite. Em todos os casos, associe `message.status` pela sessão e por `payload.id`. O ID externo do evento inclui o estado. Confira separadamente a entrega no telefone e os recibos da Meta. Registre leitura ou reprodução somente quando observadas.

No receptor padrão, abra o SQLite de teste em modo somente leitura. A consulta usa parâmetros vinculados em privado e retorna apenas estados e contagens. Execute uma vez por ID de saída.

```sql
WITH recibos AS (
  SELECT CAST(body AS TEXT) AS evento FROM events
)
SELECT json_extract(evento, '$.payload.status') AS estado, count(*) AS total
FROM recibos
WHERE json_extract(evento, '$.session') = :sessao
  AND json_extract(evento, '$.event') = 'message.status'
  AND json_extract(evento, '$.payload.id') = :id
  AND json_extract(evento, '$.payload.status') IN ('sent','delivered','read','played','failed','deleted')
GROUP BY estado;
```

Se houver `failed`, registre somente os códigos numéricos do erro. Sem confirmação, confira aparelho, assinatura, fila e receptor antes de decidir sobre nova tentativa. Uma falha após upload pode deixar o objeto na Meta. Não reenvie automaticamente. A [prova de repetição](../cloud-entrada.md#reenvio-de-um-lote) usa ambiente local.

Guarde por etapa apenas o horário UTC, tipo, código HTTP, estados observados, contagens, resultado da comparação e limitação. Não compartilhe o banco, IDs, números, mensagens, URLs privadas, tokens ou anexos. Ao encerrar, restaure a configuração de teste e trate os dados pela retenção acordada.
