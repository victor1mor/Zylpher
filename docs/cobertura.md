# Cobertura dos testes e paridade funcional

O inventário reúne as operações do OpenAPI e registra as implementações locais.
A matriz mostra o que está construído e como verificar cada operação. Uma prova funcional confirma o efeito esperado.
Um benchmark comparativo acrescenta as latências dos três motores com carga
equivalente. [Contrato OpenAPI](../openapi.json) · [Medições](desempenho.md)

## Inventário do que já está construído

| Área | Operações do OpenAPI | Situação e prova a registrar |
| --- | --- | --- |
| Observabilidade | `getHealth`, `getMetrics` | Publicadas. [Sondas medidas no Zylpher pareado](benchmarks/2026-12-07-health-metrics-wsl2.json), com autenticação e formato Prometheus verificados. Medir os contadores com tráfego em uma instância com webhooks configurados e comparar sondas que chequem os mesmos componentes. |
| Sessões | `listSessions`, `getSession`, `createSession`, `startSession`, `getSessionQR`, `stopSession`, `logoutSession`, `deleteSession` | Publicadas. Listagem medida nos três motores com [instâncias vazias](benchmarks/2026-12-07-sessions-wsl2.json) e [uma sessão pareada](benchmarks/2026-12-07-sessions-paired-wsl2.json). [Consulta individual do estado](benchmarks/2026-12-07-session-status-wsl2.json) medida com os três vínculos ativos. [Criação, início, QR e exclusão](benchmarks/2026-12-07-session-qr-wsl2.json) confirmados em sessões novas, com parada no Zylpher e no WAHA. Restam as medidas da leitura humana, da sessão pronta e da desvinculação em contas descartáveis. |
| Diretório e conversas | `listContacts`, `checkNumber`, `listChats` | Publicadas. [Cadastro do próprio número de teste](benchmarks/2026-12-07-number-check-wsl2.json) medido nos três motores. [Leitura de 409 contatos e três conversas em comum](benchmarks/2026-12-08-contacts-chats-wsl2.json) medida nos três, com carga controlada em uma Evolution API descartável. |
| Estado da conversa | `markRead`, `sendChatPresence`, `setChatArchived` | Publicadas. [Recibo do Zylpher confirmado no celular, respostas de presença nos três motores e resultado de arquivamento por motor](benchmarks/2026-12-07-direct-chat-state-wsl2.json). Restam recibos com mensagens distintas por motor, observação do indicador no celular e observação independente do arquivamento pela Evolution API. |
| Grupos | `listGroups`, `createGroup`, `getGroup`, `listGroupParticipants`, `setGroupAdmin` | Listagem, criação e consulta de participantes publicadas. [Listagem](benchmarks/2026-12-07-groups-wsl2.json) e [consulta individual](benchmarks/2026-12-07-group-detail-wsl2.json) medidas nos três motores. A consulta individual usou o binário local do Zylpher e confirmou o mesmo grupo e dois participantes nas três APIs. A [prova de criação](benchmarks/2026-12-08-group-create-wsl2.json) confirmou um grupo por motor com as mesmas duas contas. Na [prova da listagem de participantes](benchmarks/2026-12-08-group-participants-wsl2.json), os dois JIDs e os indicadores de administrador e superadministrador conferiram com o WAHA GOWS. Na [prova de papéis](benchmarks/2026-12-08-group-admin-wsl2.json), o `PATCH` do Zylpher promoveu e rebaixou um participante em um grupo real com duas contas. Ambas as contas confirmaram a alteração, e a mutação sem Bearer retornou `401`. |
| Mensagens | `sendText`, `sendMedia`, `editText`, `revokeMessage` | Publicadas. Uma mensagem de [texto](benchmarks/2026-12-07-group-text-wsl2.json) e uma [imagem](benchmarks/2026-12-07-group-image-wsl2.json) de cada motor confirmadas no celular de teste. [Três edições e revogações](benchmarks/2026-12-07-direct-messages-wsl2.json) confirmadas no celular em conversa individual. Medir a entrega e a chegada do webhook e exercitar os demais tipos de mídia. |
| Anexos recebidos | `downloadMedia`, `deleteMedia` | Publicadas. [Download, SHA-256 e exclusão](benchmarks/2026-12-07-webhook-zylpher-wsl2.json) confirmados no Zylpher para documento e JPEG. Para comparar os motores, exercitar o mesmo fluxo de armazenamento, download e remoção local, quando disponível. |
| Canal oficial | `sendHelloWorld` | Implementada localmente. A entrega continua pendente na prova registrada. Medir em uma rodada própria com a Cloud API. |

As rotas `addGroupParticipant` e `removeGroupParticipant` aceitam um JID
por chamada. Os testes locais confirmaram `invite_required` sem inclusão.
No grupo real, a remoção retornou `204` e a adição retornou `200 added`.
As duas contas confirmaram a contagem de membros passar de 2 para 1 e voltar
a 2. [Prova de adição e remoção](benchmarks/2026-12-08-group-membership-wsl2.json)

O receptor isolado armazenou [`session.status`, `message.sent` e `message.received` assinados](benchmarks/2026-12-07-webhook-zylpher-wsl2.json).
A rota `getGroupInviteLink` respondeu `200` duas vezes no grupo da segunda
conta, pelo adaptador nativo do Zylpher. As consultas devolveram o mesmo
link, comparado em memória. A instância de teste voltou com o mesmo
pareamento após o reinício autorizado.
[Prova da consulta do convite](benchmarks/2026-12-08-group-invite-wsl2.json)

A rota `revokeGroupInviteLink` retornou `200` no grupo da segunda conta.
O adaptador nativo confirmou que o WhatsApp passou a rejeitar o convite
anterior e que o novo aponta para o mesmo grupo. O registro preserva
somente os resultados. [Prova de revogação](benchmarks/2026-12-08-group-invite-revoke-wsl2.json)

Na imagem enviada pela segunda conta, a prova confirmou o grupo e o
autor separadamente. Para eventos de envio, a prova
[mediu latência e confirmou retentativa no Zylpher e na Evolution API](benchmarks/2026-12-07-webhook-delivery-recovery-wsl2.json).
O [WAHA GOWS isolado](benchmarks/2026-12-08-webhook-waha-wsl2.json)
também teve a latência medida e repetiu a entrega após HTTP 503.

Para cada cenário, registrar motor e versão, dados preparados, sucesso ou
falha e detalhes que alterem a interpretação. Quando faltar uma operação
equivalente, registrar o resultado funcional de cada motor e deixar a
comparação de velocidade pendente para esse cenário.

## Paridade funcional e gratuidade

A meta do Zylpher é cobrir os fluxos equivalentes das versões de referência
do WAHA e da Evolution API, com implementação própria, auto-hospedagem e
sem assinatura, taxa por mensagem ou plano de recursos cobrados pelo
Zylpher. O repositório adota a [Apache-2.0](../LICENSE).

O WAHA tornou públicos os recursos anteriormente incluídos no Plus a
partir da versão 2026.6.1. A Evolution API publica condições adicionais
na licença do seu repositório. A Cloud API segue as tarifas da Meta, e
o custo da infraestrutura depende de onde o operador hospeda o serviço.
[WAHA Community](https://waha.devlike.pro/blog/waha-2026-6/) ·
[Licença da Evolution API 2.3.8](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/LICENSE) ·
[Preços da Plataforma do WhatsApp Business](https://whatsappbusiness.com/products/platform-pricing/)

Depois de medir o que existe, cruzar os fluxos do WAHA GOWS e da Evolution
API Baileys com este inventário. Registrar separadamente as capacidades de
outros motores, integrações e da Cloud API. Cada lacuna que entrar no
roadmap deve ter um fluxo de uso definido e uma prova de aceite.
