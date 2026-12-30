# Zylpher v1.4.0 — recursos, provas e limites

> Este registro descreve a v1.4.0. A [validação da v1.5.0](provas/validacao-local.md) atualiza as provas do painel, de Chatwoot, RabbitMQ, Kafka e dos demais fluxos. Consulte os [19 critérios atuais](provas/aparelhos.md#conferência-por-linha) para planejar a rodada com aparelhos.

A v1.4.0 acrescenta 53 operações à v1.3.1. A contagem abaixo usa pares de método e caminho. Os novos recursos em rotas existentes não aumentam esse número.

| Escopo | Operações |
| --- | ---: |
| Já disponíveis na v1.3.1 | 47 |
| Grupos | 11 |
| Contatos, perfil e privacidade | 11 |
| Canais e comunidades | 20 |
| Rótulos comerciais | 4 |
| Resposta verificada, dois envios condicionais e template personalizado | 4 |
| Configurações da conversa, pedido de histórico e recusa de chamada | 3 |
| **Total da API autenticada** | **100** |

O [contrato da API](../openapi.json) e o [cliente Go](../client/client.gen.go) cobrem essas operações. O [callback da Meta](cloud-webhook.openapi.json) tem autenticação própria e não entra nessa conta. Operação de API e fluxo de usuário têm escopos diferentes. A contagem de rotas não mede a conclusão do roadmap.

## O que foi verificado localmente

- **Contrato.** As 47 operações da v1.3.1 conservaram método, caminho e identificador. Os 100 identificadores têm métodos no cliente Go. O contrato principal tem 86 caminhos e o callback da Meta tem dois métodos em um caminho próprio.
- **Fila.** Uma queda forçada antes ou depois da gravação no catálogo recuperou uma conversa sem duplicá-la. A [prova de contenção](desempenho.md#recuperação-e-leitura-durante-gravações-no-windows) registra também os picos observados e as repetições com o limite original.
- **Painel.** O Chrome usou o roteador Go e o motor simulado em larguras de 320, 390 e 1360 px. Uma confirmação incorreta de exclusão preservou as sessões. Depois da mudança do vínculo, duas abas antigas receberam 412 para texto e mídia, sem envio. Reabrir a conversa permitiu um envio por operação.
- **Cloud e integrações.** Os testes locais verificaram assinatura, gravação de eventos em múltiplos destinos e recuperação após falha. A repetição do lote da Meta que antes gerava oito pendências para três eventos passou a registrar três por destino. O receptor valida a conta de origem da resposta antes de enviar. Uma entrega externa sem confirmação pode exigir conferência manual.
- **Histórico.** A revogação recebida antes da mensagem impediu a reaparição de quatro registros. O pedido de mensagens anteriores foi conferido com resposta simulada. O transporte sintético não confirmou o envio ao aparelho e retornou 502.
- **Armazenamento.** Um servidor MinIO isolado no Linux passou nos modos MinIO e compatível com S3. Foram exercitados envio, leitura após reinício, integridade, cancelamento, bloqueio de troca de armazenamento e expiração. O bucket ficou vazio no fim.

## Validação do conjunto

No Windows, entre 29 e 30 de dezembro de 2026, passaram as verificações abaixo com Go 1.27.4. O teste de exclusão durante entrega por Socket.IO excedeu cinco segundos em uma execução anterior. A limpeza do teste passou a fechar o banco HTTP mesmo se a preparação falhar. As duas suítes finais passaram com o prazo original.

```sh
go test -mod=readonly -p 2 -timeout 15m ./...
go test -race -mod=readonly -p 2 -timeout 15m ./...
go vet -p 2 ./...
go build -mod=readonly -p 2 ./cmd/... ./client
npm --prefix panel test
```

No Linux pelo WSL, em 30 de dezembro, passaram `go vet`, a compilação e a suíte completa com `-race` e os arquivos temporários em disco. Na primeira execução após o ajuste do catálogo, `TestLabelBinding` atingiu o limite da conexão simulada antes de testar os rótulos. A repetição isolada passou três vezes em disco. A suíte também passou com arquivos temporários em memória. Os limites permaneceram iguais.

## Antes de ativar

Pare o serviço e guarde uma cópia consistente dos bancos e anexos. Use uma única instância do motor por diretório de dados. Atualize o motor, o cliente e o receptor juntos. Não abra o histórico ampliado com binários antigos, que podem confundir a direção das mensagens. Revise os [exemplos de configuração](../deploy/zylpher.env.example) e habilite apenas os destinos que podem receber o conteúdo.

### Migração da v1.3.1

- **Painel.** Use a pasta `panel/` da mesma versão, disponível no código-fonte. O painel é iniciado separadamente dos executáveis Go. Consulte o [guia do painel](painel.md).
- **Cliente Go.** As assinaturas anteriores permanecem. Se inicializar `Chat`, `ListTextHistoryParams`, `ReceivedText`, `CreateGroupRequest` ou `MarkReadRequest` por posição, nomeie os campos antes de recompilar. Essas estruturas ganharam campos.
- **Requisições.** Evite chaves repetidas em JSON. Ao criar um grupo, envie apenas os campos previstos no contrato. Veja a [regra de versão da sessão](conversas.md#envio-condicionado) se o cliente usa `If-Match`.
- **Anexos.** A [troca de armazenamento](armazenamento.md) não migra arquivos. Havendo anexos pendentes, o motor bloqueia a troca para preservar os dados.
- **Serviços externos.** Use uma conversa de teste autorizada. Revise destino, consentimento e custo antes de habilitar integrações ou respostas automáticas.

## Estado dos dez itens

Os itens 1, 2, 4 e 5 mantêm as provas originais de sessão, conversas, grupos e histórico. No item 6, continuam as restrições do [levantamento de formatos](cobertura.md). A audiência do Status não está sob controle suficiente para expor publicação. A observação tardia de mensagens temporárias não mede a hora exata da expiração.

| Item | Disponível na v1.4.0 | O que falta provar |
| --- | --- | --- |
| 3. Cloud | Texto, template com parâmetros posicionais de texto, upload e envio de imagem, documento, áudio, vídeo e figurinha. [Entrada autenticada e recibos](cloud-entrada.md). | Conta de teste habilitada, recebimento e confirmação de entrega em aparelho, entrada assinada pela Meta e mídia de ida e volta. |
| 7. [Painel](painel.md) | Sessões, QR, filas, contatos, conversa, mensagens, anexos e confirmação das operações destrutivas. | Pareamento pelo celular, conversa com retorno real, teclado e leitor de tela nos fluxos novos. |
| 8. [Integrações](integracoes.md) | Chatwoot, Typebot, Dify, OpenAI e transcrição. Fila persistente, seleção de uma conversa por processo e retorno condicionado ao aparelho original. | Conversa dedicada em cada serviço com falha, reconciliação e recuperação. Testar o modelo de transcrição escolhido com áudio autorizado. |
| 9. [Destinos](destinos.md) | HTTP, Socket.IO, RabbitMQ, SQS e Kafka. Gravação conjunta, fila e contadores por destino. | Repetir a indisponibilidade com servidor RabbitMQ, serviço SQS e cluster Kafka de teste. Há prova anterior com servidor Socket.IO oficial local. |
| 10. [Mídia](armazenamento.md) | Disco, S3 e MinIO, catálogo SQLite por armazenamento, validação do conteúdo e expiração. | Bucket isolado no S3 da AWS. MinIO local e simulador HTTPS não comprovam políticas da conta AWS. |

## Matriz ampliada

O estado abaixo acompanha as 19 linhas abertas da matriz de paridade, sem contar de novo as operações que já pertencem ao plano principal.

| Linha | Evidência local ou limite | Verificação que ainda decide o aceite |
| --- | --- | --- |
| 1. Conversas | [Catálogo](conversas.md), horários, não lidas na sincronização, arquivamento, fixação e silêncio. | Conferir contra dois aparelhos. Faltam favoritos, listas personalizadas e contagem contínua. |
| 2. Contatos | [Busca, nomes, perfil, foto, QR e equivalência conhecida de identificadores](contatos-privacidade.md). | Confirmar com duas contas. A biblioteca não oferece gravação sincronizada de contatos. |
| 3. Leitura e presença | Recibo com autor em grupo, arquivamento, digitação, gravação e eventos opcionais de entrega. | Confirmar o efeito no segundo aparelho, inclusive quando recibos estiverem desativados. |
| 4. Controles | Fixar conversa, silenciar, marcar não lida, estrela em mensagem recebida e bloqueio privado. | Provar ida e reversão. Faltam fixação de mensagem, alertas específicos e denúncia. |
| 5. Histórico | [Direção, tipo, busca, exportação paginada, edições, revogações e pedido de histórico anterior](historico.md). | Confirmar o transporte com o celular. O histórico ampliado guarda o tipo de mídia e omite o conteúdo protegido. |
| 6. Transmissão | O adaptador fixado recusa listas de transmissão comuns. | Exigir lista nativa e prova de destinatário e resposta privada antes do envio. |
| 7. Permissões de grupo | [Nome, descrição, foto, leitura e alterações de permissões](grupos.md). | Provar cada ação aceita e recusada como membro e administrador. |
| 8. Entrada e saída | Prévia, convite, entrada, solicitações, aprovação, recusa e saída. | Conferir a entrada de fato, ordenação e limites com vários participantes. |
| 9. Eventos | Sem construtor e confirmação completos de convite e RSVP no vínculo. | Criação, privacidade, atualização, lembretes e cancelamento seguem sem prova. |
| 10. Colaboração | Permissão de compartilhar histórico na criação do grupo e vínculos de comunidades. | Faltam envio do histórico a novos membros, temas, marcadores e conversa derivada. |
| 11. Canais | [Consulta, seguir, silenciar, publicação de texto, edição, exclusão, reações e contadores](canais-comunidades.md). | Confirmar papel, publicação e leitura. Faltam diretório, administração de papéis, enquetes, assinatura e promoção. |
| 12. Comunidades | Criação, consulta e associação de subgrupos com verificações. | Conferir convites, permissões, respostas aos anúncios e saída em comunidade de teste. |
| 13. Chamadas | [Estados observados e comando de recusa individual](conversas.md). | Provar a recusa no aparelho. Faltam voz, vídeo, ligações em grupo, agenda, links, histórico, convidados e controles de mídia. |
| 14. Perfil e privacidade | Consulta das configurações fornecidas pelo canal e alteração do nome e recado próprios. | Conferir a visibilidade real com duas contas. A alteração da foto própria e controles protegidos permanecem no cliente oficial. |
| 15. Conta | A Zylpher gerencia o próprio vínculo por QR. | Migração, restauração, aparelhos alheios, chaves de acesso, segundo fator e recuperação continuam sob controle do aplicativo oficial. Não foram ensaiados. |
| 16. Interface | Painel local testado em três larguras com Chrome. Pesquisa limitada à página e aviso de atividade por consulta periódica. | Repetir com tecnologias assistivas e comparar fluxos com aplicativos móveis e desktop. |
| 17. Business | Cloud e [rótulos observados na conta vinculada](rotulos.md). | Validar perfil comercial, consentimento, respostas rápidas, horário, ausência, catálogo, pedidos, carrinho, mensagens interativas, Flows e custos conforme conta e região. |
| 18. Região | Há recursos próprios de aplicativo, conta e país. | Verificar disponibilidade para a conta escolhida antes de avaliar pagamentos, interoperabilidade, tradução, IA ou compartilhamento externo. |
| 19. Inventário | Comparação documental abaixo. | Repetir a prova nas três instalações com as mesmas operações e condições. Atualizar a cobertura pública apenas com versões e evidências comparáveis. |

## Comparação de integrações

A tabela separa o que foi ensaiado nesta árvore do que consta nos projetos externos. Não foi executado um novo benchmark dos concorrentes.

| Operação comum | Zylpher v1.4.0 | WAHA | Evolution API |
| --- | --- | --- | --- |
| Criar, iniciar e acompanhar sessão | Rotas HTTP e painel Aurea | [Painel e sessões](https://waha.devlike.pro/docs/how-to/dashboard/) | [Gerenciamento de instâncias](https://github.com/evolution-foundation/evolution-api) |
| Receber evento | Webhook assinado e quatro opções de transporte | [Webhooks e WebSocket](https://waha.devlike.pro/docs/how-to/events/) | [WebSocket, RabbitMQ, SQS e Kafka](https://github.com/evolution-foundation/evolution-api) |
| Encaminhar para atendimento e bots | Uma conversa autorizada por receptor | Requer prova por integração | [Chatwoot, Typebot, Dify e OpenAI](https://github.com/evolution-foundation/evolution-api) |
| Guardar mídia remotamente | Adaptadores por configuração | Requer prova da versão instalada | [S3 e MinIO](https://github.com/evolution-foundation/evolution-api) |

Para uma comparação executada, fixe as versões, use os mesmos dois aparelhos e arquivos sintéticos, guarde o ID de cada evento e interrompa o receptor antes da confirmação. Depois de reiniciar, compare integridade, atrasos, ausências e duplicatas por operação. Confirme o isolamento excluindo somente a sessão de teste e mantendo uma sessão de controle. WebSocket e Socket.IO exigem clientes diferentes.

## Limites externos

A [plataforma empresarial da Meta](https://developers.facebook.com/documentation/business-messaging/whatsapp/overview/) separa mensagens, templates e webhooks. A presença do recurso na documentação não habilita a conta. O orçamento, as permissões e as aprovações comerciais precisam ser confirmados antes de testes com cobrança.

A Meta descreve a [proteção de backups](https://about.fb.com/news/2025/10/making-it-easier-to-encrypt-whatsapp-chat-backups/), a [tradução no aplicativo](https://about.fb.com/news/2025/09/introducing-message-translations-whatsapp/) e a [interoperabilidade para usuários elegíveis na Europa](https://about.fb.com/news/2025/11/messaging-interoperability-whatsapp-enables-third-party-chats-for-users-in-europe/). Nenhuma dessas publicações estabelece uma API equivalente para esta sessão vinculada.
