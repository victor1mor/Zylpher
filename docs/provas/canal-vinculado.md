# Prova local do canal vinculado

Em 30/12/2026, o teste usou a versão `v0.0.0-20261216173742-6986d8707c02`
do `whatsmeow` fixada em [go.mod](../../go.mod). O
[contrato](../../openapi.json) contém 106 operações em 91 caminhos.
Os números de linha do adaptador abaixo se referem a essa versão.
O ensaio usou bancos temporários, contas sintéticas e servidores locais.
O [roteiro em dois aparelhos](aparelhos.md) continua pendente.

## Resultados reproduzíveis

Na raiz da Zylpher, execute os comandos abaixo para gerar o cliente e
repetir o recorte com o detector de concorrência.

```sh
go generate ./client
go test -race -p 2 ./internal/engine ./internal/api ./internal/genclient -run 'TestContact|TestLocalChat|TestTextHistory|TestSessionPrecondition|TestChatSettingValidation|TestRequestHistory|TestRequestedHistory|TestExtendedHistory|TestHistoryMigration|TestReceivedTextHistory|TestInitialTextHistorySync|TestGeneratedClientIsCurrent|TestSocial|TestOpenAPI' -count=1
```

Os três pacotes passaram. O teste de consumo do cliente por outro módulo
também passou em execução separada. Os testes opcionais de serviço instalado
e distribuição pelo Git ficaram sem execução.

| Prova | Resultado observado |
| --- | --- |
| `TestLocalChatHistory` e `TestLocalChatWithoutHistory` | Um recebimento repetido, um envio próprio e dois lotes não duplicaram a contagem. Reiniciar preservou as marcas e listas. A consulta por autor incorreto falhou. Expurgo, revogação e remoção do dispositivo eliminaram os dados correspondentes. Sem histórico, favoritos funcionaram e a contagem ficou ausente. |
| `TestLocalChatReadWhileWebhookBlocked` | Antes da correção, tentar fixar um texto enquanto o webhook aguardava devolveu `not found`. Após ordenar a gravação desde a entrada do evento em ambos os modos de histórico, a fixação passou e a contagem permaneceu zerada depois da liberação do webhook. |
| `TestTextHistoryRoute`, `TestSessionPrecondition` e `TestChatSettingValidation` | O cliente paginou com os filtros anteriores. O servidor recusou trocar o filtro de fixadas durante a paginação. Uma sessão trocada resultou em HTTP 412 tanto no pedido de lote quanto na alteração da conversa. O catálogo retornou `Cache-Control: no-store`. |
| `TestContactControlsProtocol` | O cliente real, conectado ao servidor sintético, verificou o bloqueio por LID e por correspondência já conhecida. Um registro inválido e uma associação incerta não produziram falso desbloqueio. Houve sucesso na troca do QR e na mudança de confirmação de leitura. Uma resposta positiva do transporte sem mudança observável produziu erro nas duas operações. Uma configuração com exceções ficou preservada. |
| `TestContactBusinessProtocol` | Perfis da própria conta e do contato, categorias, horários e link comercial com rascunho. O cliente recusou outro titular, URL fora do padrão e destino de grupo. |
| `TestContactPrivacyCondition` | O cliente Go transmitiu a versão da sessão nas duas alterações novas. A versão antiga foi recusada antes de chegar ao provedor. |
| `TestSocialRoutes`, `TestSocialLinkedAccountGuards`, `TestSocialChannelBoundaries` e `TestSocialCommunityBoundaries` | Rotas, validação do tipo de destino, papéis e limites passaram em simulação. Ainda falta comprovar os efeitos no serviço externo. |

## O que o vínculo permite verificar

**Conversas e histórico.** Em `appstate/encode.go`, os construtores
`BuildPin`, `BuildMute`, `BuildArchive`, `BuildMarkChatAsRead` e `BuildStar`
tratam configurações nativas de conversa e estrela. A versão examinada
não oferece o mesmo conjunto de escrita e confirmação para favoritos,
listas pessoais, fixação de uma mensagem ou alertas por conversa.
[Ações locais](../../internal/engine/chat_local.go) alteram somente o banco
da sessão. A [contagem](../../internal/engine/whatsapp_history.go) mede
o histórico retido desde a ativação do recurso. `unread_at_sync` preserva
o valor importado. A atualização no outro aparelho e a entrega de um
[lote anterior](../../internal/engine/whatsapp_history_request.go) exigem prova real.

**Contatos e privacidade.** O [adaptador](../../internal/engine/contact_tools.go)
consulta bloqueio individual com a mesma requisição de `user.go:989`.
Como `parseBlocklist` em `user.go:959` ignora entradas malformadas,
a consulta compara o número de itens lidos com o da resposta e valida os
identificadores. Ela não devolve a lista. A alteração de bloqueio continua
em `POST /chats/settings`, ação `block`, via `UpdateBlocklist`.
`GetContactQRLink` em `user.go:133` permite invalidar o link de contato.
`SetPrivacySetting` em `privacysettings.go:63` atualiza o cache do cliente.
Por isso a Zylpher consulta de novo com `TryFetchPrivacySettings(ctx, true)`.
O [guia de privacidade](../contatos-privacidade.md) lista as oito opções
escalares. A prova de protocolo exercitou a escrita de `read_receipts`.
Confirmar cada opção com duas contas ainda é necessário. Não há escrita
de listas de exceção, audiência do Status, controles de segurança ou foto
própria. O adaptador não fornece uma operação completa de sincronização
de edição da agenda. O ajuste de prazo padrão em `privacysettings.go:108`
não oferece uma leitura equivalente para confirmar a mudança.

**Canais.** [O motor](../../internal/engine/social.go) já consulta papéis,
cria e segue canais, silencia, publica e gerencia texto, registra reações
e consulta contadores. Em `newsletter.go:28`, a assinatura de atualizações
é temporária. O evento `NewsletterLiveUpdate` em `types/events/events.go:700`
não equivale a uma assinatura comercial nem fornece gestão de papéis.
O envio de arquivos em `upload.go:211` usa um fluxo de publicação sem
criptografia do anexo e exige identificador de mídia próprio do canal.
Ele não integra o envio privado de anexos. Não houve publicação pública,
compra, promoção, diretório ou enquete nativa nesta prova.

A leitura de publicações e contadores identifica mídia e legenda sem baixar o arquivo. O [teste de protocolo](../../internal/engine/social_test.go) inclui mensagens protegidas e confirmação do papel da sessão na comunidade. Falta a observação em canal de laboratório.

**Comunidades e grupos.** `group.go:58`, `:165`, `:180` e `:589`
fornecem criação, desvinculação, associação e consulta dos subgrupos.
[O motor](../../internal/engine/social_community.go) confere o papel da
conta e protege o grupo de anúncios. As [rotas de grupo](../grupos.md)
tratam permissões, convites, pedidos e saída. A permissão de compartilhar
histórico na criação do grupo não transfere mensagens. Convites,
permissões, saída e respostas aos anúncios em uma comunidade de teste
ainda precisam de confirmação. Não houve envio de histórico a novos
membros, alteração de temas, marcadores ou criação de conversa derivada.

**Eventos de agenda.** `types/events/events.go:525` informa alterações
administrativas de grupo. A constante `EncSecretEventResponse` em
`msgsecret.go:36` identifica uma categoria de resposta protegida.
O conjunto de construtores públicos em `send.go` e `msgsecret.go` não
oferece uma operação completa com convite, verificação dos convidados,
resposta e confirmação de presença. A prova não cobre criação, edição,
lembrete, cancelamento ou proteção da lista de convidados.

Para verificar os limites externos, use somente as contas do laboratório.
Registre os resultados sem QR, telefones, identificadores, convites,
conteúdo ou nomes pessoais. A revogação do QR de contato invalida o link
antigo. Só a ensaie com autorização para perder esse link.
