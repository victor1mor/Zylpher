# Prova em dois aparelhos

Este roteiro acompanha as 19 linhas da [matriz ampliada](../entrega-local.md#matriz-ampliada). Seguem pendentes os resultados em aparelhos. Uma resposta HTTP comprova apenas o que o motor observou.

## Preparar sem contas

Na raiz do projeto, use Python 3 com a biblioteca padrão.

```sh
python -B scripts/prova_aparelhos.py
python -B scripts/prova_aparelhos.py --autoteste
```

O primeiro comando confere as rotas GET no contrato e a numeração da matriz e deste roteiro. Não lê chaves nem abre a rede. O segundo cria um servidor temporário em loopback com dados fictícios. Verifica saída sanitizada, controle presente e ausente, identificadores diferentes, paginação e temporária encontrada indevidamente. Também testa grupo com prazo zero e recusa prazo inválido, chave de catálogo vazia, endereço externo e nome de sessão inválido.

O autoteste cobre o marcador antigo na segunda página, o limite de páginas, cursores repetidos ou inválidos e a diferença entre texto próprio e recebido. Testa a contagem local com zero, campo ausente e conversa duplicada. Confere a restrição de envio no grupo e a reversão nos dois vínculos.

Antes da prova real, reserve duas contas de laboratório com consentimento, aparelhos A e B e um motor isolado. Confira as versões, os relógios em UTC e as permissões. Use apenas arquivos e textos sintéticos. Desative respostas automáticas e destinos externos alheios ao ensaio. Confira o estado inicial e combine a reversão de cada ação. Se o perfil necessário não existir, marque **bloqueado**.

## Observar somente após autorização

Use variáveis temporárias de processo. Mantenha seus valores fora do histórico do terminal, arquivos do repositório e evidências. A chave deve pertencer ao motor isolado.

| Variável | Requisito |
| --- | --- |
| `ZYLPHER_ADDR` | Somente `127.0.0.1:PORTA`. O padrão é `127.0.0.1:7360`. Verifique a instância antes de informar a chave. |
| `ZYLPHER_API_KEY` | Chave da API local. |
| `ZYLPHER_PROVA_A` e `ZYLPHER_PROVA_B` | Nomes distintos das duas sessões de teste em `WORKING`. Verifique nos aparelhos se pertencem a contas diferentes. |
| `ZYLPHER_PROVA_GRUPO` | Opcional. Identificador do grupo restrito de teste. Confere o grupo e consulta o prazo nos dois vínculos. |
| `ZYLPHER_PROVA_SO_ADM` | Opcional. Com grupo definido, espere `1` para envio limitado a administradores ou `0` para todos os membros. |
| `ZYLPHER_PROVA_AUTOR` | Autor privado de A conforme observado em B. Obrigatório para a temporária ou o texto anterior. Também serve para o Status se a origem coincidir. |
| `ZYLPHER_PROVA_AUTOR_STATUS` | Autor observado na lista de Status de B. Informe se divergir do autor privado ou se testar somente Status sem definir `ZYLPHER_PROVA_AUTOR`. |
| `ZYLPHER_PROVA_STATUS` | Opcional. ID do Status sintético de A recebido por B. |
| `ZYLPHER_PROVA_TEMPORARIA` | Opcional. ID da mensagem privada temporária de A para B. Exige [histórico local](../historico.md#configuração) em B, autor, conversa e controle. |
| `ZYLPHER_PROVA_CONVERSA` | JID da conversa privada conforme aparece em `GET /sessions/{name}/chats` de B. Informe separadamente mesmo quando igual ao autor. |
| `ZYLPHER_PROVA_CONTROLE` | ID de um texto comum recebido de A nessa conversa, distinto da temporária. Envie antes de ligar o prazo e mantenha o texto visível nas páginas consultadas durante toda a prova. |
| `ZYLPHER_PROVA_NAO_LIDAS_B` | Opcional. Número inteiro esperado de mensagens locais não lidas em B. Exige a conversa privada e o histórico ativo. |
| `ZYLPHER_PROVA_ANTERIOR` | Opcional. ID de um texto comum anterior, recebido de A em B e distinto dos demais marcadores. Exige conversa privada, autor e histórico ativo. |
| `ZYLPHER_PROVA_PAGINAS` | Com temporária ou texto anterior, escolha de 1 a 10 páginas de até 50 registros cada. O padrão é 1. O programa usa o cursor da resposta anterior. |

O script remove o sufixo numérico de dispositivo dos JIDs individuais. Ele preserva a distinção entre telefone e LID. Confira os identificadores na sessão de teste antes da primeira leitura e mantenha o histórico sem expurgo durante o período. Se o controle não puder ser confirmado, não use a ausência da temporária como evidência.

Com autorização para leitura das duas contas, rode uma vez por observação.

```sh
python -B scripts/prova_aparelhos.py --ler
```

Esse modo só usa GET no motor local, sem proxy e sem seguir redirecionamentos. Consulte primeiro as políticas do laboratório. Algumas consultas podem acionar leituras do WhatsApp pelo motor. Os identificadores opcionais de conversa e grupo passam pela URL local. Desative registros de URLs, cabeçalhos e corpos do lado do servidor.

O programa confere saúde e vínculo. Em B, procura os alvos opcionais antes das consultas de catálogo. Lê conversas, contatos, grupos, rótulos, canais, comunidades e privacidade e confere a versão de cada vínculo ao terminar. A consulta de Status não envia recibo. As respostas ficam em memória, com limite de 8 MiB por consulta e prazo de rede de 10 segundos. O programa não acessa QR, convites ou arquivos, não marca leitura e não altera configurações.

O JSON informa códigos HTTP, contagens, horários UTC, disponibilidade e resultados booleanos. A saída 1 indica falha, mudança de sessão, presença indevida da temporária ou verificação inconclusiva. O prazo do grupo deve ser um inteiro sem sinal de 32 bits. Zero significa desligado. Um prazo omitido ou inválido reprova a leitura. O mesmo vale para um identificador inválido nas listas de catálogo.

Quando não encontra a temporária com o autor esperado, o programa exige `controle_encontrado=true` e o fim da paginação. Se faltar o controle, se restarem páginas ou se o ID aparecer com outro autor, marca `inconclusiva=true` e sai com 1. Um cursor repetido, inválido ou acompanhado de uma página vazia interrompe a consulta com falha. Nenhum cursor aparece no relatório.

Para Status, o ID observado apenas com outro autor também deixa a leitura inconclusiva. A simples ausência do ID pode ser esperada depois do vencimento. É preciso registrar a presença antes do prazo e seguir os controles da virada de 24 horas.

`http` igual a zero indica falha local de transporte, limite ou leitura. Descarte a rodada se `vinculo_estavel` for falso. A saída zero não fecha o aceite manual. Lista vazia, ausência de autorização e recurso sem suporte são resultados diferentes.

## Leituras opcionais da matriz

- **Linha 1.** Informe a contagem esperada antes e depois da leitura local. Exija `B.chats.nao_lidas_conferem=true` em cada etapa. O verificador exige uma única conversa correspondente e um inteiro em `local_unread_count`. O valor da sincronização não substitui essa contagem. Confira os recibos da linha 3 separadamente.
- **Linha 5.** Escolha um texto antigo conhecido no celular e confirme sua ausência em todo o histórico local antes do pedido. Nesse controle inicial, espere saída 1 com `B.anterior.encontrado=false`, `formato=true`, `inconclusiva=false` e nenhuma página restante. Após o [pedido autorizado](../historico.md#pedir-mensagens-anteriores), repita a leitura e exija `encontrado=true` com o autor correto e saída zero. O verificador só consulta o histórico. Confirme separadamente o recibo e o vínculo do lote com o pedido.
- **Linha 7.** Confira `grupo.envio_confere=true` em A e B no estado inicial, após a ação autorizada e após a reversão. Ajuste o valor esperado em cada leitura. O campo `only_admins_can_send` precisa ser booleano. A leitura do atributo por si só não comprova o comportamento de envio de um membro.

## Virada de 24 horas

1. Na conversa privada e no grupo de teste, guarde o prazo anterior. Com consentimento, ative 24 horas e confira nos dois aparelhos antes de enviar. No grupo, espere `prazo` igual a `86400` nas duas leituras. Envie marcadores sintéticos separados por conversa. Registre em UTC o horário de envio e o vencimento de cada um. Mantenha um controle comum fora da janela temporária.
2. Confirme no webhook assinado apenas os metadados esperados. Confira também a ausência de conteúdo no histórico, anexo e fila. O script procura o par autor e ID nas páginas privadas de B até o limite configurado. Se `mais_paginas` for verdadeiro, complete a conferência paginada. Confira grupo e controle separadamente. Encontrar a temporária no histórico já reprova a proteção.
3. Para Status, verifique no cliente oficial a audiência limitada exclusivamente a B e o compartilhamento externo desligado. Só publique manualmente com consentimento e audiência confirmada. Aborte se houver dúvida. A Zylpher não publica Status. Registre os horários do evento e a presença do item em B. Se o prazo for menor, separe esse caso da prova de 24 horas.
4. Para cada alvo, defina T pelo prazo original do item. Observe o aplicativo em A e B e faça leituras perto de T menos 60 segundos, T menos 5 segundos, T mais 5 segundos e T mais 60 segundos. Use os horários de início e fim da consulta. Se uma consulta cruzar T, registre o intervalo e repita. Guarde a última presença e a primeira ausência. Uma ausência observada apenas depois do prazo não determina o instante da expiração.
5. Mantenha os vínculos conectados. Não revogue o item, reinicie o processo ou altere o relógio. O catálogo de Status fica em memória e comporta até 256 itens. Perda do vínculo, reinício, descarte por capacidade ou revogação invalidam a inferência de expiração. Verifique o controle comum e restaure os prazos e a audiência anteriores.

## Conferência por linha

Execute somente operações disponíveis e autorizadas. Registre o que cada aparelho mostrou antes e depois, incluindo recusa e reversão quando aplicáveis. Uma limitação do cliente oficial ou da biblioteca permanece **bloqueada** até existir suporte verificável.

| Linha | Prova e critério de aceite |
| --- | --- |
| 1. Conversas | Compare ordem, horários, não lidas, arquivo, silêncio e fixação em A e B. Envie duas mensagens de teste e confira a contagem local. Separe favoritos e listas locais dos estados sincronizados. |
| 2. Contatos | Compare busca, equivalência de identificadores, nome e foto permitida em ambas as contas. Confira QR só na tela privada. Registre a limitação de gravação sincronizada. |
| 3. Leitura e presença | Confirme no segundo aparelho recibos privados e em grupo com autor correto, digitação e gravação. Repita com recibos desativados, observe a diferença e restaure. |
| 4. Controles | Aplique e reverta fixação, silêncio, não lida, estrela e bloqueio privado. Confira o efeito de cada ação e a consulta de bloqueio. Separe alertas e mensagens fixadas localmente. Não faça denúncia de teste. |
| 5. Histórico | Compare direção, edição, revogação, tipos, busca, paginação e exportação. Confirme a chegada do lote pedido ao celular além do aceite HTTP. Confira temporárias e Status pelo roteiro acima. |
| 6. Transmissão | Exija lista nativa, destinatários exclusivos e resposta privada. Com adaptador incompatível, confirme a recusa e interrompa. |
| 7. Permissões de grupo | Em grupo descartável, compare leitura e mudanças de nome, descrição, foto e permissões como membro e administrador. Verifique recusa sem efeito. Confira também o grupo com prazo explicitamente desligado. |
| 8. Entrada e saída | Com participantes autorizados, confira prévia, pedido, ordem, limites, recusa, aprovação, entrada efetiva e saída. Invalide o convite de teste ao fim. |
| 9. Eventos | Confira suporte a convite, privacidade, RSVP, edição, lembrete e cancelamento. Sem criação e confirmação pelo vínculo, registre o limite. |
| 10. Colaboração | Verifique permissão e visibilidade de histórico para novo membro, temas, marcadores e conversa derivada. Confirme se há entrega efetiva além da opção de criação. |
| 11. Canais | Use canal exclusivo do laboratório. Confira papel, seguir, silêncio, leitura, publicação, edição, reação, contadores e retirada. Registre disponibilidade de diretório, papéis, enquetes, assinatura e promoção sem contratar serviços. |
| 12. Comunidades | Confira convite, associação e remoção de subgrupo, permissões, respostas a anúncios e saída em comunidade descartável. |
| 13. Chamadas | Combine uma chamada de A para B. Verifique evento e recusa individual em ambos. Separe voz, vídeo, grupo, agenda, links, histórico, participantes e controles ainda indisponíveis. |
| 14. Perfil e privacidade | Compare visibilidade de nome, recado e foto entre A e B. Teste somente mudanças reversíveis combinadas e restaure. Revogar QR invalida o código anterior e exige autorização específica. |
| 15. Conta | Pareie apenas o vínculo de teste por QR e confira a sessão. Não mexa em aparelhos alheios, migração, restauração, chaves de acesso, segundo fator ou recuperação. |
| 16. Interface | Siga o [guia do painel](../painel.md). Teste teclado e leitor de tela, zoom, foco, contagens, alertas com permissão e recusa, chamada ao celular, retorno de texto e mídia. Compare no celular e no desktop. |
| 17. Business | Registre elegibilidade, consentimento, perfil, rótulos, respostas rápidas, horário, ausência, catálogo, pedidos, carrinho, interativas, Flows e custos. Separe Cloud e vínculo. Não efetue compra nem envio pago. |
| 18. Região | Confira disponibilidade para a conta escolhida de pagamentos, interoperabilidade, tradução, IA e compartilhamento. Registre restrições sem expor conteúdo ou iniciar transação. |
| 19. Inventário | Fixe versões de Zylpher, WAHA e Evolution API. Repita as mesmas operações nas três instalações com os mesmos aparelhos e arquivos, condições de falha e recuperação. Registre latência, integridade, perdas, duplicatas e isolamento por operação. |

## Registro sanitizado

Use uma linha por observação. Guarde o JSON fora do repositório. Exclua as variáveis de teste do ambiente ao encerrar. Não copie identificadores, credenciais, QR, nomes, mensagens, arquivos ou capturas de tela para o relatório.

| Linha e etapa | Versões | UTC inicial e final | A | B | Motor | Resultado e limite | Reversão conferida |
| --- | --- | --- | --- | --- | --- | --- | --- |
| A preencher | | | | | | Pendente | |
