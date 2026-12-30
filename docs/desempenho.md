# Desempenho do Zylpher, WAHA e Evolution API

## Listagem de sessões vazias em 30/12/2026

O Zylpher teve o menor p95 nas três séries. Na mediana dos p95, a
latência ficou **91,5% abaixo do WAHA GOWS** e **88,7% abaixo da
Evolution API Baileys**. A comparação vale para a listagem autenticada
sem vínculos. Ela não mede mensagens, sessões ativas ou chamadas à Meta.

| Motor | Versão | Requisições medidas | p50 (ms) | p95 (ms) | p99 (ms) |
| --- | --- | ---: | ---: | ---: | ---: |
| Zylpher | `v1.4.0` | 2.700 | 0,4835 | 0,7215 | 1,7806 |
| WAHA GOWS | `gows-2026.11.1` | 2.700 | 4,0894 | 8,4840 | 12,6784 |
| Evolution API Baileys | `v2.3.8` | 2.700 | 4,8397 | 6,3742 | 8,0695 |

Cada coluna de latência mostra a mediana dos três percentis calculados
separadamente, com 900 amostras por série e motor. Os p95 do Zylpher
foram 0,6788, 0,7215 e 1,4244 ms. As séries usaram o mesmo loopback no
WSL 2, em rede Docker isolada. O binário do Zylpher foi recompilado
a partir do arquivo de fontes de `5d8f7ea`, correspondente à tag `v1.4.0`.

Em cada série, [o script de comparação](../scripts/benchmark.py) executou
`sessions` em três rodadas. Todas as séries começaram pelo Zylpher.
O primeiro motor alternou entre rodadas. Por motor e rodada, foram
30 consultas de aquecimento e 300 medidas, sem pausa entre pedidos.
O cronômetro incluiu a leitura do corpo. O script conferiu HTTP 200 e
lista vazia em todas as respostas.
[Resultados das três séries](benchmarks/2026-12-30-sessions-wsl2.json)

## Comparação real de sessões vazias

Em 7 de dezembro de 2026, os três serviços rodaram em contêineres Linux
amd64 no mesmo Ubuntu 24.04.5 LTS sob WSL 2, com Intel Core Ultra 7 155U
e 14 CPUs lógicas. O ambiente usou Docker 29.9.3, armazenamento ext4 com
overlay2 e portas publicadas em loopback. A Evolution API usou
PostgreSQL 15.18 e Redis 7.4.8. Antes da medição, as três APIs retornaram
HTTP 200 com zero sessões e exigiram autenticação.

| Motor | Versão | Requisições | p50 (ms) | p95 (ms) | p99 (ms) |
| --- | --- | ---: | ---: | ---: | ---: |
| Zylpher | `e506263` | 2.700 | 0,4127 | 0,6770 | 0,7970 |
| WAHA GOWS CORE | `2026.11.1` | 2.700 | 2,6732 | 4,5023 | 6,0857 |
| Evolution API Baileys | `2.3.8` | 2.700 | 6,2979 | 9,3168 | 12,5920 |

Cada coluna mostra a mediana do percentil em três execuções de 900
requisições, com o primeiro motor alternado entre execuções. O p95 do
Zylpher ficou **85,0% abaixo do WAHA GOWS** e **92,7% abaixo da Evolution
API** neste cenário. O Zylpher teve o menor p95 nas três execuções.
A listagem com grupos reais e os tempos de entrega de mensagens seguem
como medições separadas.
[Saídas das execuções e digests das imagens](benchmarks/2026-12-07-sessions-wsl2.json)

## Comparação com uma sessão pareada

O mesmo ambiente executou mais três séries de 900 chamadas por motor,
com uma sessão de teste ativa em cada um. O script conferiu o nome da
sessão e os estados `WORKING` no Zylpher e no WAHA e `open` na Evolution
API em cada resposta.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2.700 | 0,4110 | 0,6413 | 0,7585 | 132 |
| WAHA GOWS `2026.11.1` | 2.700 | 3,2791 | 5,0057 | 7,3578 | 429 |
| Evolution API Baileys `2.3.8` | 2.700 | 9,3082 | 12,2794 | 15,1097 | 931 |

O p95 mediano do Zylpher foi **87,2% menor que o do WAHA** e **94,8% menor
que o da Evolution API**. A medição inclui os corpos completos do endpoint de
cada motor, que retornam quantidades diferentes de metadados.
[Dados das três execuções](benchmarks/2026-12-07-sessions-paired-wsl2.json)

Na checagem de carga das outras listagens, Zylpher, WAHA e Evolution API
retornaram 407, 407 e 1 contatos e 0, 2 e 3 conversas, respectivamente.
As contagens registram o que cada integração havia sincronizado ou
observado naquele momento.

Depois dos envios de teste, as três APIs retornaram HTTP 200 e incluíram
o contato, a conversa individual e o grupo usados nas provas. As listas
tinham 409, 409 e 3 contatos e 3, 3 e 5 conversas no Zylpher, WAHA e
Evolution API, respectivamente. As contagens motivaram a
[rodada com catálogos equivalentes](#contatos-e-conversas-com-carga-equivalente).

## Consulta do estado de uma sessão ativa

No mesmo ambiente, três séries de 900 chamadas autenticadas por motor
consultaram uma única sessão pelo nome. Cada resposta retornou HTTP 200,
o nome esperado e o estado ativo (`WORKING` ou `open`). Os três
pareamentos continuaram ativos ao final da medição.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2.700 | 0,3690 | 0,6339 | 0,7530 | 130 |
| WAHA GOWS `2026.11.1` | 2.700 | 2,9396 | 5,1919 | 6,7201 | 530 |
| Evolution API Baileys `2.3.8` | 2.700 | 4,5054 | 6,7966 | 9,5142 | 54 |

Cada percentil é a mediana das três séries. O Zylpher teve p95
**87,8% menor que o WAHA** e **90,7% menor que a Evolution API**.
A medição inclui os metadados adicionais retornados por cada API.
[Dados das três execuções](benchmarks/2026-12-07-session-status-wsl2.json)

## Preparação de sessão descartável até o QR

A prova usou contêineres novos e uma rede Docker própria no mesmo host,
com as mesmas versões. O tempo até o QR começou antes de criar a sessão
e terminou ao validar o PNG. Entre consultas, a espera foi de 250 ms
quando o QR ainda estava indisponível. O Zylpher entregou o código
textual, renderizado localmente. O WAHA e a Evolution API entregaram PNG
binário e em Base64, respectivamente.

| Motor | Criação (ms) | Resposta de início (ms) | Até o QR (ms) | Parada (ms) | Exclusão (ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 2,6 | 513,8 | 1.048,8 | 344,1 | 1,8 |
| WAHA GOWS `2026.11.1` | 47,7 | 563,3 | 1.155,2 | 345,9 | 8,1 |
| Evolution API Baileys `2.3.8` | 63,8 | incluída na consulta | 2.299,4 | — | 85,2 |

O Zylpher e o WAHA confirmaram `STOPPED` após uma chamada própria de
parada. A Evolution API seguiu da consulta do QR para a exclusão. A
listagem ficou vazia nos três contêineres descartáveis. Cada motor teve
uma amostra e os QRs ficaram sem leitura. As três sessões originais
continuaram pareadas.
[Dados por etapa](benchmarks/2026-12-07-session-qr-wsl2.json) ·
[Sessões do WAHA](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Conexão na Evolution API](https://doc.evolution-api.com/v2/api-reference/instance-controller/instance-connect)

## Consulta de cadastro de um número

Os três motores confirmaram o cadastro da própria conta pareada de
teste em todas as respostas. Foram três rodadas de dez medições por
motor, com uma chamada de aquecimento por rodada e intervalo de 500 ms.
O número e os identificadores pessoais foram omitidos do registro.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 30 | 93,2546 | 94,4429 | 97,8578 | 20 |
| WAHA GOWS `2026.11.1` | 30 | 96,7162 | 99,4143 | 99,6423 | 76 |
| Evolution API Baileys `2.3.8` | 30 | 9,5330 | 12,7193 | 15,1730 | 77 |

A Evolution API teve o menor p95 neste cenário de consultas repetidas
ao mesmo número conhecido. A prova inclui os corpos completos das APIs.
[Dados por rodada](benchmarks/2026-12-07-number-check-wsl2.json) ·
[Consulta de contatos no WAHA](https://waha.devlike.pro/docs/how-to/contacts/) ·
[Consulta de números na Evolution API](https://skmtc.dev/evolution-foundation/apis/evolution-api-3/docs/chat/whatsappNumbers/%3Ainstance/post)

## Contatos e conversas com carga equivalente

Em 8 de dezembro, cada motor respondeu a 120 requisições por operação,
em três rodadas de 40 com cinco chamadas de aquecimento por motor em
cada rodada. O script conferiu os identificadores e a quantidade de
registros em toda resposta antes de aceitar a amostra. O tempo vai do
pedido HTTP até a leitura completa do corpo.

Zylpher e WAHA já continham os mesmos 409 identificadores de contato.
A Evolution API ativa tinha sete registros. A consulta da Evolution
usou um catálogo descartável em memória com os mesmos identificadores,
nomes sintéticos e uma mensagem de teste por conversa. O teste mede a
leitura após a preparação dos catálogos.

Nas conversas, as APIs devolveram as mesmas duas conversas individuais
e um grupo. O Zylpher retornou quatro linhas porque a segunda conta
aparece com o JID de telefone e o LID. O WAHA usou a rota de visão geral
filtrada pelos três identificadores, e a Evolution retornou três linhas
da sua base de teste. Cada rota devolveu os seus metadados completos.

| Operação | Motor | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | --- | ---: | ---: | ---: | ---: |
| Contatos | Zylpher | 2,8490 | 4,3998 | 5,5316 | 24.582 |
| Contatos | WAHA GOWS | 11,2974 | 20,7768 | 44,1807 | 25.862 |
| Contatos | Evolution API | 21,1607 | 27,6908 | 36,9141 | 118.494 |
| Conversas | Zylpher | 0,7447 | 1,2179 | 1,4764 | 297 |
| Conversas | WAHA GOWS | 16,4245 | 20,6438 | 32,4493 | 16.949 |
| Conversas | Evolution API | 9,7833 | 15,3457 | 21,6231 | 2.025 |

Os cinco pareamentos permaneceram ativos. A base temporária da
Evolution API foi descartada depois da coleta.
[Dados por rodada, versões e rotas](benchmarks/2026-12-08-contacts-chats-wsl2.json)

## Comparação com um grupo real

Os três motores retornaram o mesmo JID e nome do grupo de teste em
Ubuntu/WSL 2, com a conta pareada. Uma execução alternou a ordem dos
motores em três rodadas de dez medições por motor, com dois aquecimentos
por rodada e um segundo de pausa entre chamadas.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 30 | 98,6810 | 107,3959 | 112,5283 | 51 |
| WAHA GOWS `2026.11.1` | 30 | 4,6426 | 28,0099 | 48,4860 | 861 |
| Evolution API Baileys `2.3.8` | 30 | 550,8692 | 603,4853 | 610,1508 | 273 |

O WAHA teve o menor p95, 28,010 ms. O Zylpher ficou em segundo, com
p95 82,2% menor que o da Evolution API. Nesta amostra o p99 é o maior
valor observado. O Zylpher consulta o WhatsApp a cada listagem,
o WAHA GOWS pode manter os grupos em armazenamento local e a Evolution API
consulta também a foto dos grupos. A prova mede a latência dos endpoints
públicos com estas configurações. Uma rodada controlada de cache e consulta
remota pode isolar o custo de cada estratégia.
[Dados da execução](benchmarks/2026-12-07-groups-wsl2.json) ·
[Consulta do Zylpher](../internal/engine/whatsapp.go) ·
[Armazenamento do WAHA GOWS](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Consulta da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Consulta individual de um grupo

Três rodadas de dez medições autenticadas por motor consultaram o mesmo
grupo pelo identificador, após duas chamadas de aquecimento por rodada.
Cada resposta confirmou o JID, o nome e dois participantes. O Zylpher
rodou o binário da cópia de trabalho na instância isolada com webhooks
configurados. Os outros motores usaram as mesmas versões da listagem.

| Motor | Requisições | p50 (ms) | p95 (ms) | p99 (ms) | Corpo mediano (bytes) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Zylpher local | 30 | 165,7714 | 167,0068 | 167,5901 | 100 |
| WAHA GOWS `2026.11.1` | 30 | 4,8785 | 6,2171 | 6,5072 | 1.342 |
| Evolution API Baileys `2.3.8` | 30 | 521,2725 | 550,7735 | 569,5081 | 467 |

O WAHA teve o menor p95. O p95 do Zylpher foi 69,7% menor que o da
Evolution API. Os tempos incluem as respostas completas de cada API,
com quantidades diferentes de metadados.
[Dados por rodada e versões](benchmarks/2026-12-07-group-detail-wsl2.json)

## Prova de criação de grupos

Em 8 de dezembro, cada motor criou um grupo descartável. A mesma conta
criou os três grupos, com a mesma segunda conta como participante
inicial. As APIs retornaram HTTP 201 e um JID de grupo. O WAHA isolado
confirmou o grupo na listagem da segunda conta e as duas identidades no
detalhe. Os cinco pareamentos continuaram ativos.

| Motor | Resposta HTTP (ms) | Até observar na segunda conta (ms) |
| --- | ---: | ---: |
| Zylpher `e506263` | 874,27 | 2.196,21 |
| WAHA GOWS `2026.11.1` | 1.362,72 | 1.505,50 |
| Evolution API Baileys `2.3.8` | 1.000,66 | 1.108,56 |

O segundo tempo começa junto com o pedido de criação. Após a resposta
da API, a prova consulta a listagem da segunda conta em uma sessão
independente, com intervalo de um segundo quando precisa consultar de
novo. É o tempo até a primeira observação pela listagem. A prova
registra uma criação por motor.
[Dados da prova de criação](benchmarks/2026-12-08-group-create-wsl2.json)

## Prova de envio de texto ao grupo

Uma mensagem de teste por motor foi enviada ao mesmo grupo, com os três
pareamentos ativos. A medição termina na leitura da resposta HTTP.

| Motor | HTTP | Tempo de resposta (ms) | ID retornado |
| --- | ---: | ---: | --- |
| Zylpher `e506263` | 200 | 781,0 | Sim |
| WAHA GOWS `2026.11.1` | 201 | 454,8 | Sim |
| Evolution API Baileys `2.3.8` | 201 | 1.098,7 | Sim |

As três mensagens apareceram no histórico do grupo consultado pelo WAHA,
e o operador confirmou as três no celular de teste. A prova tem uma
amostra por motor, com tempo de resposta HTTP e confirmação funcional
no destino. O tempo até a entrega permanece sem medição.
[Dados dos três envios](benchmarks/2026-12-07-group-text-wsl2.json)

## Prova de envio de imagem ao grupo

Cada motor enviou uma cópia do mesmo PNG sintético de 616 bytes, com
256 × 192 pixels e legenda identificando o motor. O Zylpher recebeu o
arquivo no corpo da requisição. O WAHA e a Evolution API receberam os
mesmos bytes em Base64 dentro do JSON.

| Motor | HTTP | Tempo de resposta (ms) | ID retornado |
| --- | ---: | ---: | --- |
| Zylpher `e506263` | 200 | 554,5 | Sim |
| WAHA GOWS `2026.11.1` | 201 | 640,1 | Sim |
| Evolution API Baileys `2.3.8` | 201 | 1.593,4 | Sim |

O histórico do grupo mostrou as três mensagens como imagens. O operador
confirmou que as três abriram no celular. Os tempos são de uma resposta
HTTP por motor. O tempo até abrir a imagem no aparelho permanece sem medição.
[Dados dos três envios](benchmarks/2026-12-07-group-image-wsl2.json) ·
[Envio de imagem no WAHA](https://waha.devlike.pro/docs/how-to/send-messages/) ·
[Envio de mídia na Evolution API](https://doc.evolution-api.com/v2/api-reference/message-controller/send-media)

## Prova de envio de documento ao grupo

Em 8 de dezembro, cada motor enviou o mesmo arquivo de texto sintético
de 7.040 bytes ao grupo usado na prova de imagem. A segunda conta foi
observada em uma sessão independente do WAHA GOWS. O tempo até observar
o anexo começa no pedido HTTP e termina quando a API receptora retorna
o mesmo identificador. Entre consultas houve uma pausa de 250 ms quando
o anexo ainda estava indisponível.

| Motor | HTTP de envio | Resposta da API (ms) | Até observar na segunda conta (ms) |
| --- | ---: | ---: | ---: |
| Zylpher `e506263` | 200 | 1.152,37 | 1.424,80 |
| WAHA GOWS `2026.11.1` | 201 | 1.071,17 | 1.083,62 |
| Evolution API Baileys `2.3.8` | 201 | 1.030,88 | 1.305,05 |

O receptor baixou os três arquivos, conferiu o nome e confirmou os
bytes exatos e o mesmo SHA-256. Foi um envio por motor. Os cinco
pareamentos permaneceram ativos.
[Dados dos envios e downloads](benchmarks/2026-12-08-group-document-wsl2.json)

### Série de latência para o mesmo documento

Em 8 de dezembro, foram feitos 12 envios por motor com o mesmo arquivo
e grupo. A ordem do primeiro motor alternou a cada rodada. A segunda
conta começou a consultar o histórico antes do POST, com pausas de
50 ms entre consultas sem resultado. Cada chegada foi confirmada pelo
ID do WhatsApp. O maior tempo observado em cada série de 12 amostras
corresponde ao p95 pelo método de posto mais próximo.

| Motor | API p50 (ms) | API p95 (ms) | Observação p50 (ms) | Observação p95 (ms) |
| --- | ---: | ---: | ---: | ---: |
| Zylpher `e506263` | 424,44 | 1.029,12 | 490,35 | 1.094,14 |
| WAHA GOWS `2026.11.1` | 386,28 | 695,54 | 416,61 | 713,46 |
| Evolution API Baileys `2.3.8` | 580,00 | 808,86 | 732,98 | 1.220,90 |

O WAHA obteve o menor tempo nos quatro indicadores. A diferença mais
alta entre Zylpher e WAHA foi de 380,68 ms no p95 até a observação. Para
medir a contribuição de cada etapa do Zylpher, o rastreamento separa
leitura do corpo, espera pelo bloqueio, upload, confirmação do WhatsApp,
gravação da conversa e despacho do webhook.
[Amostras da série](benchmarks/2026-12-08-group-document-latency-wsl2.json)

### Texto no privado durante upload para o grupo

Na versão publicada `e506263`, quatro pares de testes alternaram entre
texto no privado sozinho e texto iniciado cerca de 50 ms depois de um
upload do mesmo documento para o grupo. A mediana do texto passou de
203,87 ms para 624,67 ms. A prova usa as mesmas duas contas de teste e
mede a resposta completa da API.
[Amostras da contenção](benchmarks/2026-12-08-group-media-contention-wsl2.json)

A versão experimental deixou o upload de grupo avançar em paralelo com
o texto no privado. Foram feitos seis pares iniciais e uma confirmação
com oito pares alternados, ambos no mesmo pareamento de diagnóstico.
Na confirmação, a consulta ao receptor iniciou antes do POST, com
pausas de 10 ms entre consultas sem resultado. O tempo do webhook de
documento inclui o download no receptor.

| Métrica na confirmação | Serial p50 / p95 (ms) | Experimental p50 / p95 (ms) |
| --- | ---: | ---: |
| API do texto no privado | 648,56 / 745,15 | 218,59 / 264,06 |
| Webhook do texto no privado | 779,53 / 930,22 | 350,80 / 437,08 |
| API do documento no grupo | 431,68 / 486,86 | 521,06 / 674,75 |
| Webhook do documento no grupo | 692,82 / 926,76 | 743,86 / 1.865,85 |

Os 16 documentos da confirmação chegaram com o SHA-256 esperado, e os
16 textos foram correlacionados por ID. O rastreamento da série inicial
mostrou até 134,01 ms de espera do documento pelo bloqueio de envio
depois do upload. O comportamento serial foi mantido devido à regressão
do documento. As marcações de rastreamento permitem medir novamente o
upload, a confirmação do WhatsApp e a gravação da conversa sem mudar a
resposta da API. Com oito amostras por condição, o p95 é o maior valor
observado.
[Resultados e etapas do A/B](benchmarks/2026-12-08-group-media-ab-wsl2.json)

### SQLite e latência do envio de documento

Em 8 de dezembro, o mesmo pareamento de diagnóstico foi usado em três
rodadas no WSL 2. Cada rodada mediu 12 documentos de 7.040 bytes no
grupo e 12 textos no privado, enviados em sequência e com primeira
operação alternada. Um envio de cada tipo aqueceu a sessão antes da
coleta. A primeira conta recebeu as mensagens da instância de
diagnóstico. Após a resposta HTTP, a sonda consultou o registro do
webhook assinado, com pausas de 20 ms entre consultas sem resultado.

| Métrica (ms) | Journal padrão p50 / p95 | WAL p50 / p95 | Repetição WAL p50 / p95 |
| --- | ---: | ---: | ---: |
| API do documento | 333,17 / 358,51 | 323,64 / 369,99 | 331,61 / 396,82 |
| Webhook do documento | 442,74 / 461,51 | 452,82 / 1.496,40 | 479,41 / 1.356,08 |
| API do texto | 154,64 / 167,90 | 124,62 / 145,14 | 124,84 / 145,69 |
| Webhook do texto | 208,26 / 230,46 | 211,84 / 1.201,89 | 202,84 / 269,49 |

Os 36 documentos chegaram com SHA-256 íntegro. A etapa de gravação da
conversa caiu de 12,22 ms para 4,73 e 4,49 ms na mediana dos rastros.
O rastreamento registrou zero aberturas TLS pelo transporte HTTP durante
40 uploads capturados em sessão aquecida. O p95 é o máximo de cada
série de 12 medições pelo método de posto mais próximo.

O journal padrão segue no produto porque o p95 do documento subiu nas
duas séries WAL. A instância de diagnóstico continuou
pareada com WAL. A tentativa de voltar ao journal padrão com o banco
aberto retornou `database is locked`, o que impediu alternar os modos na
mesma sessão. Os seis pareamentos continuaram ativos. O código registra
reutilização da conexão, envio do POST e primeiro byte da resposta no
rastreamento de upload. O rastreamento de recepção separa download e
gravação do anexo.
[Amostras e etapas da comparação](benchmarks/2026-12-08-group-document-journal-wsl2.json)

### Rastreamento do documento até o webhook

Em 8 de dezembro, o Zylpher de diagnóstico enviou o arquivo de 7.040
bytes da segunda conta ao grupo. O Zylpher da primeira conta baixou e
salvou o documento, enviou o webhook assinado ao receptor e recebeu
HTTP 204 após a gravação no SQLite. O ID de envio foi conferido no
webhook, e o SHA-256 foi conferido no anexo e no arquivo salvo. A coleta
usou eventos de arquivo e tempos de pacotes na rede da instância que
recebeu a mensagem. O artefato registra tempos, contagens e a
conferência de integridade.

| Etapa em conexão aquecida (ms) | p50 | p95 |
| --- | ---: | ---: |
| Início da chamada até resposta da API de envio | 341,40 | 510,99 |
| Resposta da API até o primeiro tráfego HTTPS associado ao download | 100,91 | 130,72 |
| Do primeiro pacote até o último payload HTTPS associado ao download | 3,93 | 5,38 |
| Gravação do binário e dos metadados do anexo | 0,34 | 1,02 |
| Metadados salvos até o POST do webhook | 26,28 | 75,69 |
| POST até o HTTP 204 do receptor | 29,83 | 44,73 |
| Início da chamada até o HTTP 204 do webhook | 503,40 | 620,44 |

Foram 12 envios. O p95 é o maior valor observado em cada etapa pelo
método de posto mais próximo. O fluxo HTTPS foi associado ao anexo pelo
volume recebido, pela proximidade da gravação do arquivo e pela
separação do socket persistente do WhatsApp.

Uma série adicional de seis envios observou **quatro transações SQLite
antes do download em todas as amostras**. Da última atividade de entrada
observada no socket do WhatsApp até o início do fluxo HTTPS, a mediana
foi de 60,82 ms. Os arquivos de journal do banco `whatsapp.db` ficaram
abertos por 54,64 ms nessa janela, na mediana da soma por amostra. A
mediana da proporção por amostra foi de 90%. Houve ainda uma transação
de enfileiramento do webhook com mediana de 16,51 ms e uma transação no
receptor com mediana de 18,21 ms.

Após 100 s sem envios, uma amostra abriu outra conexão TCP. O fluxo
HTTPS levou 15,42 ms, e o webhook respondeu em 574,11 ms desde o início
do envio. Os quatro journals anteriores ao download somaram 61,40 ms
naquela amostra.

O código grava a atividade da conversa antes de começar o download. O
banco monitorado também recebe gravações feitas pela biblioteca WhatsApp.
A captura de arquivo localiza as quatro transações, sem atribuir um
comando SQL específico a cada uma. O foco para a próxima comparação é
o SQLite do Zylpher que **recebe** a mensagem, onde se concentrou a
espera antes do download.
[Tempos, integridade e estado dos pareamentos](benchmarks/2026-12-08-group-document-webhook-stages-wsl2.json)

### WAL no Zylpher que recebe o documento

No mesmo processo e pareamento, foram medidos 20 documentos de 7.040 bytes
no grupo e 20 textos no privado por série. A linha de base usou `DELETE`.
As duas séries seguintes usaram WAL apenas no `whatsapp.db` do Zylpher
que recebeu as mensagens. O emissor, a fila de webhooks e o banco que
registra o POST conservaram suas configurações. Cada série alternou a
ordem de documento e texto. O mesmo ID foi conferido no evento assinado,
com HTTP 204 após a gravação no receptor.

| Medida (ms) | DELETE p50 / p95 | WAL p50 / p95 | WAL repetição p50 / p95 |
| --- | ---: | ---: | ---: |
| Início do envio até webhook do documento | 421,13 / 481,93 | 400,84 / 519,01 | 407,81 / 446,63 |
| Resposta da API até webhook do documento | 88,85 / 100,36 | 51,15 / 60,32 | 45,96 / 61,21 |
| Última entrada do socket WhatsApp até início do HTTPS | 64,21 / 76,57 | 23,66 / 30,43 | 22,32 / 33,83 |
| POST até HTTP 204 do webhook do documento | 17,40 / 20,81 | 23,97 / 30,52 | 19,85 / 27,31 |
| Início do envio até webhook do texto | 186,17 / 197,98 | 172,03 / 188,01 | 166,21 / 181,08 |

O intervalo entre a resposta da API e o webhook do documento caiu 42,4%
e 48,3% na mediana. A espera antes do download caiu nas duas séries WAL.
Na primeira, o p95 de ponta a ponta subiu junto com o p95 da API de
envio, de 393,27 para 468,85 ms. Na repetição, a API teve p95 de 398,68 ms
e o p95 total caiu para 446,63 ms. Os percentis usam o posto mais próximo.
Cada p95 corresponde ao 19º valor de uma série de 20 amostras.

Os 60 documentos tiveram SHA-256 conferido, os 60 textos foram
correlacionados por ID e todos os 120 webhooks responderam com HTTP 204.
Os seis pareamentos continuaram ativos. O SQLite retornou
`database is locked` na tentativa de voltar a `DELETE` com o banco em uso.
O WAL permaneceu restrito à instância de teste, com `quick_check` válido.
A comparação foi sequencial, com uma linha de base seguida de duas
séries WAL. A configuração padrão do produto continua em `DELETE`.
[Amostras, percentis e estado final](benchmarks/2026-12-08-receiver-wal-webhook-wsl2.json)

### Confirmação do p95 com DELETE e WAL alternados

O Zylpher da primeira conta enviou o documento de 7.040 bytes ao grupo
e o texto de controle ao privado da segunda conta. A nova instância
isolada da segunda conta recebeu todas as mensagens. O mesmo processo,
pareamento e socket do WhatsApp foram usados nas 12 rodadas, com troca
entre `DELETE` e WAL no `whatsapp.db` a cada rodada. A troca fechou
conexões ociosas do SQLite, preservou a sincronização `FULL` e incluiu
uma verificação de integridade. O aquecimento ficou fora das amostras.

| Medida (ms) | DELETE p50 / p95 | WAL p50 / p95 |
| --- | ---: | ---: |
| Início do envio até webhook do documento | 527,15 / 625,45 | 505,92 / 554,31 |
| Resposta da API até webhook do documento | 99,21 / 116,83 | 55,08 / 73,32 |
| Última entrada no socket do WhatsApp até início do HTTPS | 101,75 / 116,11 | 39,44 / 52,93 |
| POST até HTTP 204 do webhook do documento | 11,15 / 13,56 | 21,23 / 25,48 |
| Início do envio até webhook do texto | 267,55 / 285,25 | 236,73 / 257,41 |

O p95 de ponta a ponta caiu 11,4% para o documento e 9,8% para o texto.
A etapa de maior ganho foi antes do início do download. O p95 do POST
até o 204 do receptor do webhook subiu nesta rodada. Esse banco manteve
sua configuração durante o teste. Cada tipo teve 24 amostras por modo.
O p95 corresponde ao 23º valor ordenado pelo método do posto mais próximo.

Os 96 webhooks responderam com HTTP 204. Os 48 documentos foram
conferidos por SHA-256, e os 48 textos foram correlacionados por ID. Ao
final, a instância do teste voltou para `DELETE` e os sete pareamentos
continuaram ativos. O controle de journal foi compilado apenas para o
receptor isolado do ensaio.
[Rodadas, amostras e verificação final](benchmarks/2026-12-08-receiver-wal-alternating-wsl2.json)

## Lote de fechamento do comparativo de envios

Em 8 de dezembro, as mesmas duas contas e o mesmo grupo foram usados
para medir Zylpher `e506263`, WAHA GOWS `2026.11.1` e Evolution API
Baileys `2.3.8` no WSL 2. A ordem dos motores alternou a cada rodada.
Foram oito envios por operação e motor com formato equivalente. A
latência até o webhook termina no HTTP 204 do mesmo receptor Zylpher
da segunda conta. Cada ID foi conferido no evento persistido. O p95
pelo método de posto mais próximo é o maior valor das oito amostras.

| Formato | Motor | API p50 / p95 (ms) | Webhook p50 / p95 (ms) |
| --- | --- | ---: | ---: |
| Texto | Zylpher | 213,14 / 232,58 | 314,17 / 343,54 |
| Texto | WAHA GOWS | 169,29 / 632,76 | 340,64 / 850,95 |
| Texto | Evolution API | 330,45 / 642,08 | 480,40 / 846,83 |
| Imagem JPEG | Zylpher | 582,09 / 721,89 | 868,48 / 1.203,16 |
| Imagem JPEG | WAHA GOWS | 519,25 / 768,20 | 767,35 / 996,43 |
| Imagem JPEG | Evolution API | 689,54 / 1.183,03 | 1.118,22 / 1.454,42 |
| Vídeo MP4 | Zylpher | 471,37 / 528,44 | 563,28 / 627,27 |
| Vídeo MP4 | WAHA GOWS | 523,53 / 1.638,82 | 686,58 / 1.786,39 |
| Vídeo MP4 | Evolution API | 624,58 / 1.002,26 | 763,74 / 1.147,09 |
| Nota de voz | Zylpher | 450,79 / 476,86 | 545,81 / 557,88 |
| Nota de voz | WAHA GOWS | 431,79 / 550,19 | 582,89 / 690,11 |
| Nota de voz | Evolution API | 566,06 / 758,85 | 711,18 / 912,95 |
| Áudio MP3 | Zylpher | 417,76 / 440,11 | 516,56 / 529,60 |
| Áudio MP3 | WAHA GOWS | Entregue como documento | Fora da comparação de áudio |
| Áudio MP3 | Evolution API | 565,06 / 602,06 | 704,35 / 759,08 |

Os 113 envios tiveram HTTP 204 no webhook. Em 112, o formato recebido
correspondeu ao cenário. A rota `/api/sendFile` do WAHA entregou o
MP3 como documento. Os outros dois motores entregaram áudio comum.
Na imagem, a Evolution API recodificou a entrada JPEG de 7.320 bytes
para 6.247 bytes. O SHA-256 conferiu com o arquivo armazenado pelo
receptor em todos os anexos. Zylpher e WAHA preservaram os bytes da
imagem, e os três preservaram vídeo e nota de voz.
[Envio de arquivos no WAHA](https://waha.devlike.pro/docs/how-to/send-messages/#send-file) ·
[Preparação de mídia da Evolution API 2.3.8](https://raw.githubusercontent.com/evolution-foundation/evolution-api/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts#L2523-L2551)

Também foram exercitados o download de áudio, nota de voz e vídeo pela
API pública do Zylpher receptor, com HTTP 200 e SHA-256 correspondente
ao arquivo original. Em nove chamadas de recibo de leitura, com três
mensagens distintas por motor, as APIs aceitaram todas as operações.
As medianas foram 1,58 ms no Zylpher, 4,75 ms no WAHA e 6,26 ms na
Evolution API. A prova do recibo termina na resposta da API. A
exibição dos tiques no aparelho ficou pendente neste lote.

O lote encerra a rodada de benchmarks de envios com os três motores.
As provas de desvinculação descartável e da Cloud API seguem na matriz
de cobertura, com critérios próprios. O WAHA principal participou de
todas as operações previstas. A instância auxiliar já reportava
`FAILED` antes do lote. Os seis pareamentos que estavam ativos
continuaram ativos até o fim.
[Amostras dos envios, recibos e downloads](benchmarks/2026-12-08-media-parity-final-wsl2.json)

## Prova de edição e revogação em conversa individual

Cada motor enviou um texto de teste para a única outra conta do
grupo. O operador viu a edição das três mensagens no celular. Em seguida,
os motores revogaram as mesmas mensagens, e o operador confirmou o
efeito nas três.

| Motor | Envio, HTTP / ms | Edição, HTTP / ms | Revogação, HTTP / ms |
| --- | ---: | ---: | ---: |
| Zylpher `e506263` | 200 / 241,2 | 204 / 189,8 | 204 / 198,5 |
| WAHA GOWS `2026.11.1` | 201 / 115,7 | 200 / 103,5 | 200 / 110,2 |
| Evolution API Baileys `2.3.8` | 201 / 540,8 | 200 / 544,2 | 201 / 525,2 |

A primeira consulta ao histórico do WAHA após as edições ainda mostrou
os três textos originais. Após as revogações, a consulta retornou zero
textos da prova. Os tempos registram uma resposta HTTP por operação
e motor.
[Dados por operação](benchmarks/2026-12-07-direct-messages-wsl2.json)

## Estado da conversa individual

O Zylpher enviou o recibo de uma mensagem recebida na conversa de teste
com HTTP 204 em 342,0 ms. A conta remetente mostrou os dois tiques azuis.
Só o Zylpher enviou o recibo desta mensagem para atribuir o efeito ao
motor. O tempo de exibição no aparelho ficou sem medição.

| Motor | Indicador de digitação, HTTP / ms | Encerramento, HTTP / ms |
| --- | ---: | ---: |
| Zylpher | 204 / 24,9 | 204 / 1,9 |
| WAHA GOWS | 201 / 8,6 | 201 / 6,0 |
| Evolution API Baileys | 201 / 2.018,0 | incluído após espera de 2 s |

O ciclo de presença enviou os estados ao mesmo contato. As respostas
medem uma chamada por estado. A aparição do indicador ficou sem observação
no celular. A resposta da Evolution API inclui a espera configurada.

O Zylpher arquivou e desarquivou a conversa com HTTP 204 e confirmou
as duas mudanças no cache local. A Evolution API aceitou as duas chamadas
com HTTP 201. A etapa de arquivar pela Evolution API ficou sem confirmação
no cache do Zylpher. O estado final observado voltou ao original, com a
conversa desarquivada e sem fixação. A matriz do WAHA GOWS indica que as
rotas de arquivar e desarquivar estão indisponíveis nesse motor.
[Dados por etapa](benchmarks/2026-12-07-direct-chat-state-wsl2.json) ·
[Matriz de chats do WAHA](https://waha.devlike.pro/docs/how-to/chats/#features) ·
[Presença na Evolution API 2.3.8](https://raw.githubusercontent.com/evolution-foundation/evolution-api/2.3.8/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Sondas do Zylpher no WSL 2

Com uma sessão ativa e o dispatcher de webhooks desativado, cada rota
teve 100 chamadas autenticadas. As duas retornaram HTTP 401 no controle
sem chave. `/health` respondeu `ok`, e `/metrics` expôs as quatro séries
da fila de webhooks no formato Prometheus.

| Rota | p50 (ms) | p95 (ms) |
| --- | ---: | ---: |
| `/health` | 0,4922 | 0,7380 |
| `/metrics` | 0,4931 | 0,7100 |

[Dados das sondas no WSL 2](benchmarks/2026-12-07-health-metrics-wsl2.json)

## Receptor de webhooks isolado do Zylpher

O receptor local persistiu eventos assinados de `session.status`,
incluindo a transição para `WORKING` na instância extra. Também armazenou
`message.sent` com a sessão, o ID e o destino do envio de teste. A fila
ficou vazia após a primeira transição para `STARTING`, e o receptor
respondeu HTTP 401 a um POST sem assinatura. Os três motores de
comparação permaneceram pareados.

O evento assinado `message.received` identificou o grupo em dois casos.
Um documento sintético de 80 bytes foi sincronizado entre dois aparelhos
da conta principal. Uma imagem JPEG de 97.683 bytes chegou da segunda
conta, com remetente e ID conferidos pelo histórico independente do WAHA.
Nos dois casos, o download retornou HTTP 200 e o SHA-256 calculado
conferiu com o evento e o cabeçalho da API. A exclusão local retornou
HTTP 204, seguida de HTTP 404 ao tentar baixar novamente. A prova foi
funcional e usou um arquivo de cada tipo.
[Dados do receptor de teste](benchmarks/2026-12-07-webhook-zylpher-wsl2.json)

## Latência e recuperação dos webhooks

Em 12 envios de texto para a própria conta de teste, o Zylpher registrou
o webhook `message.sent` assinado em **329,43 ms no p50** e **514,37 ms no
p95**, a partir do início da requisição de envio. A resposta da API teve
p50 de 250,37 ms e p95 de 459,39 ms. O receptor guardou os eventos em
SQLite, consultado em modo somente leitura a cada 2 ms. A série usou
dois aquecimentos e 650 ms de pausa entre envios. O p95 foi a maior
observação desta amostra.

Na Evolution API Baileys `2.3.8`, o evento `SEND_MESSAGE` teve **p50 de
499,91 ms** e **p95 de 511,63 ms** em 12 envios para a própria conta,
com o mesmo aquecimento e intervalo. A resposta HTTP teve p50 de
472,97 ms e p95 de 480,59 ms. O receptor da Evolution API usou a ponte
Docker e registrou a chegada após gravar em SQLite. O Zylpher usou seu
receptor com verificação HMAC no mesmo espaço de rede. As duas medições
incluem caminhos diferentes de recepção.

Em uma prova separada, somente o processo receptor ficou pausado por
6,26 s. A API de envio retornou HTTP 200. A fila mostrou uma pendência e
uma falha, com zero registros do evento no receptor durante a pausa.
Após iniciar a retomada, o receptor registrou o mesmo ID uma única vez
em 551,24 ms. A fila zerou e registrou uma retentativa. Os três motores
originais e a instância extra continuaram ativos durante a prova.

Na prova da Evolution API, o receptor devolveu HTTP 503 na primeira
tentativa e HTTP 204 na segunda para o mesmo ID, **5,30 s** depois.
A sessão continuou ativa e a configuração original de webhook foi
restaurada. Os cenários de falha foram diferentes nos dois motores.
[Implementação de webhooks da Evolution API 2.3.8](https://github.com/evolution-foundation/evolution-api/blob/2.3.8/src/api/integrations/event/webhook/webhook.controller.ts)

A rodada preliminar foi descartada após interferência da instrumentação
de escrita na fila do OverlayFS. A fila recuperou a integridade, o evento
pendente já constava no receptor e a coleta repetida usou apenas leitura.
[Amostras, métricas e recuperação](benchmarks/2026-12-07-webhook-delivery-recovery-wsl2.json)

Em 8 de dezembro, o WAHA GOWS `2026.11.1` foi medido em uma instância
isolada, com o webhook configurado antes do pareamento da segunda conta
de teste. Em 12 envios para a própria conta, o p50 e o p95 até a
observação do registro no SQLite foram **170,65 ms** e **255,59 ms**.
O receptor marcou a inserção em 149,23 ms no p50 e 175,65 ms no p95.
A marca de inserção antecede a confirmação da transação. A leitura
começou após a resposta da API, que teve p50 de 143,55 ms e p95 de
170,11 ms. A série usou dois aquecimentos e pausas de 650 ms.

O receptor conferiu HMAC-SHA512 e devolveu HTTP 503 ao primeiro envio
do evento de teste. O WAHA apresentou o mesmo identificador **2,01 s**
depois e recebeu HTTP 204. A retentativa estava configurada com intervalo
constante de 2 s. Os três motores originais e as duas instâncias isoladas
continuaram conectados. Os receptores, as contas e os pontos de leitura
variaram entre as séries.
[Amostras e retentativa do WAHA](benchmarks/2026-12-08-webhook-waha-wsl2.json)

## Linha de base no Windows

As medições de 7 de dezembro de 2026 usaram o binário Zylpher `e506263`
em Windows 11 (build 26300), Intel Core Ultra 7 155U, com a API autenticada
em loopback, conexão HTTP persistente e zero sessões cadastradas. Cada
linha inclui 900 requisições em três rodadas após aquecimento.

| Série | Operação | p50 (ms) | p95 (ms) | p99 (ms) |
| --- | --- | ---: | ---: | ---: |
| Prova inicial | `GET /health` | 0,3810 | 0,6631 | 1,1174 |
| Prova inicial | `GET /sessions` | 0,3327 | 0,4561 | 0,6304 |
| Script, 18:07 UTC | `GET /sessions` | 0,3507 | 0,7669 | 2,3495 |
| Script, 18:09 UTC | `GET /sessions` | 0,2577 | 0,4029 | 0,4919 |

O `/health` serve como controle da API local. As séries de `/sessions`
mostram a variação entre execuções. A comparação entre os três motores
usa os dados do Ubuntu/WSL 2.

## Picos de gravação da fila no Windows

Em 28/12/2026, no Windows, o mesmo código da ZYL-9 teve sete avisos em
120 envios regulares e nenhum em outra série de 120. O primeiro lote levou
11,16 s a mais. As duas séries usaram o servidor de teste local e a fila
SQLite com WAL e `synchronous=FULL`.

| Série regular no Windows | Avisos acima de 100 ms | Acima de 500 ms | Maior gravação | Tempo do lote |
| --- | ---: | ---: | ---: | ---: |
| ZYL-8, `ee92afb` | 3/120 (2,50%) | 1 | 1.616,43 ms | 84,06 s |
| ZYL-9, `53554b9` | 7/120 (5,83%) | 3 | 622,77 ms | 89,66 s |
| ZYL-9, repetição isolada | 0/120 | 0 | até 100 ms | 78,50 s |

Na primeira série da ZYL-9, as três gravações acima de meio segundo
levaram 555,36 ms, 620,21 ms e 622,77 ms.
Nas rajadas e na recuperação, foram zero avisos em 120 operações de cada
tipo. A repetição isolada fica fora das [720 operações da comparação](../ROADMAP.md#comparação-com-a-zyl-8-em-ee92afb).
Só nela se mediu a espera acumulada pela conexão da fila, de 0,54 ms,
incluindo o trabalho em segundo plano.

O [aviso da fila](../internal/engine/whatsapp_pending.go) mede o comando
SQL, incluindo a sincronização. A espera pela conexão e a atualização do
catálogo ficam fora. O tempo do lote inclui pausas e esvaziamento da fila.
A ZYL-7 registrou uma espera em `FlushFileBuffers` em outra prova.
Em 28/12 ainda não havia medição dessa chamada nos picos da ZYL-9.

### Dez rodadas no Windows

Em 29/12/2026, **24 das 26 gravações acima de 100 ms passaram pelo menos
98% do tempo em `FlushFileBuffers`**, a chamada do Windows para sincronizar
o arquivo WAL da fila. No maior pico, na sétima rodada, foram 2.558,65 ms
dos 2.559,18 ms. A causa da demora dentro do Windows continua em aberto.

O servidor local recebeu uma vez cada um dos 2.400 envios. As outras 1.200
operações simularam confirmações durante a recuperação. Nas 30 séries a
fila esvaziou e o último horário de cada conversa conferiu. Uma operação
esgotou o prazo para obter a conexão da fila e gravou diretamente no
catálogo. Por isso houve 3.599 gravações na fila, todas sem erro de SQL.

| Gravação na fila | Avisos acima de 100 ms | Acima de 500 ms | Mediana | p95 | p99 | Máximo |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Regular | 23/1.200 | 7 | 4,54 ms | 25,60 ms | 308,43 ms | 2.559,18 ms |
| Rajadas | 1/1.199 | 0 | 3,54 ms | 15,44 ms | 33,32 ms | 147,73 ms |
| Recuperação | 2/1.200 | 0 | 4,05 ms | 19,82 ms | 46,19 ms | 193,07 ms |
| Total | 26/3.599 | 7 | 4,02 ms | 21,19 ms | 60,95 ms | 2.559,18 ms |

A tabela mede o comando SQL da fila. Nas rodadas de 1 a 10, houve
**0, 3, 1, 8, 1, 0, 3, 6, 0 e 4 avisos**. Na recuperação, a sincronização
explicou apenas 34,06 de 117,09 ms e 14,98 de 193,07 ms. A parte restante
desses dois atrasos continua sem explicação.

Nos 2.400 envios, o tempo desde o retorno de `SendMessage` ao adaptador
até o retorno de `SendText` teve mediana de 4,06 ms, p95 de 22,18 ms e
p99 de 103,38 ms. Houve 25 retornos acima de 100 ms, nove acima de 500 ms.
Na segunda rodada, o envio 82 da rajada esperou 1.000,78 ms pela conexão,
gravou diretamente no catálogo e retornou em 1.031,53 ms. O aviso de
gravação lenta não cobre essa espera. O envio seguinte esperou 314,46 ms
pela conexão e levou mais 147,73 ms no SQL.

Em um controle separado, atrasamos a confirmação do `DELETE` que remove
uma pendência já gravada no catálogo. Com 125 ms de atraso, a gravação
seguinte conseguiu a conexão nas três tentativas. Com 1,25 s, as três
recorreram ao catálogo. Os dois horários foram preservados em cada teste.
Isso reproduz uma causa possível da espera. A carga principal não registrou
qual operação ocupava a conexão na segunda rodada.

Mantivemos a sincronização completa. Alterar apenas o prazo da conexão
não encurta uma sincronização já iniciada. A [prova de disputa pela
conexão](#disputa-pela-conexão-da-fila) separou a leitura da remoção.

### Como a carga foi medida

O teste rodou entre 10h44 e 11h03 (UTC−03) em Windows 11 Pro 10.0.26300
amd64, Go 1.27.4, volume C em NTFS, código `6ebe9af`. Usamos um teste Go
temporário com `-overlay` e uma cópia de teste de `modernc.org/sqlite`
v1.64.0 para cronometrar as chamadas bem-sucedidas de `FlushFileBuffers`
no WAL da fila. A fila usa uma conexão. Cada comando medido incluiu uma
dessas chamadas. O controle de 125 ms gerou um aviso em 127,78 ms, dos
quais 2,28 ms em sincronização. Controles e aquecimentos ficaram fora do total.

Os [dados por rodada e por operação](benchmarks/2026-12-29-queue-windows.json)
incluem as durações abaixo de 100 ms. Os percentis usam o posto mais
próximo nas amostras individuais. Zero pode indicar intervalo abaixo da
resolução do relógio. Os contadores de disco, coletados a cada segundo,
incluem todas as atividades do volume, inclusive a própria prova.

O teste Go original (`TestZ8Rate`) usou um arquivo temporário com
`go test -overlay`. Ele não está no repositório. Para reproduzir a carga,
usar o [servidor de teste](../internal/engine/fakeserver_test.go) no pacote
`internal/engine`, com bancos temporários e sem conta real. O script de
comparação HTTP desta página mede outras operações.

1. Registrar commit, versão do Go e do Windows, volume dos bancos, horário
   e atividade concorrente de disco. Usar Windows nativo e executar uma
   série por vez, sem `-race` nem outras suítes em paralelo. Na fila, conferir
   WAL e o valor 2 de `PRAGMA synchronous`. Verificar a captura do aviso com um
   atraso de 125 ms em um banco separado, fora dos totais.
2. Abrir uma sessão nova por cenário. Nos dois cenários de envio, alternar
   12 conversas sintéticas com `SendText`. Excluir dois envios de aquecimento
   por cenário e aguardar a fila esvaziar antes de começar a contagem.
3. Fazer 120 envios com 650 ms de pausa entre eles. Na série de rajadas,
   fazer 12 grupos de dez envios com 50 ms de pausa dentro de cada grupo
   e 650 ms entre grupos.
4. Para a recuperação, usar três lotes de 40 conversas distintas. Reter o
   escritor do catálogo com `BEGIN IMMEDIATE`, chamar `recordSentChat` com
   pausas de 50 ms entre chamadas e liberar com `ROLLBACK` após 4 s desde
   o início do lote. Nas 30 repetições, a 40ª chamada começou em até
   2,92 s após a primeira.
   Aguardar a fila esvaziar antes do lote seguinte. Essas 120 operações
   simulam confirmações locais e ficam separadas dos 240 envios.

Por rodada e cenário, registrar avisos por tentativa de gravação na fila,
picos acima de 500 ms, falhas de conexão, erros SQL, emergências e duração
total. Para calcular p50, p95, p99 e máximo, coletar **todas** as durações
em uma prova temporária, inclusive as inferiores a 100 ms. Separar a espera
pela conexão, o comando SQL e o tempo entre confirmação e retorno do envio.
Conferir uma mensagem por envio confirmado, fila vazia e último horário
correto por conversa. Guardar apenas tempos e contagens, sem identificadores.

### Disputa pela conexão da fila

Em 29/12/2026, nos 1.680 envios com a política atual e sem atraso
artificial, a espera acumulada pela conexão foi de 524,78 ms.
**A remoção de pendências já salvas no catálogo coincidiu com 513,44 ms
(97,8%) dessa espera.** A leitura coincidiu com 3,45 ms. A maior espera
individual foi de 22,82 ms. O episódio de 1 s da prova anterior não se
repetiu espontaneamente.

Fizemos outros 3.600 envios locais, em 30 séries de 120, incluindo os
1.680 acima. Cada série usou 12 grupos de dez envios, com 650 ms entre
grupos. Duas variantes temporárias esperaram 75 ou 15 ms sem nova atividade
antes de começar a processar a fila, com limite de 1 s por espera inicial.
O envio continuou gravando a pendência imediatamente com `synchronous=FULL`.

Cada par de linhas compara séries alternadas no mesmo ritmo, sem atraso
artificial. A espera é a soma por linha. O p95 mede o retorno do envio
após a confirmação. A última coluna estima a mediana do tempo entre o fim
da última gravação na fila e o fim da última remoção de cada série.

| Pausa entre envios | Início do processamento | Envios | Espera somada | p95 do retorno | Até a última remoção |
| --- | --- | ---: | ---: | ---: | ---: |
| 50 ms | Imediato | 240 | 22,82 ms | 10,34 ms | 16,83 ms |
| 50 ms | Após 75 ms | 240 | 1,13 ms | 7,00 ms | 212,19 ms |
| 5 ms | Imediato | 480 | 318,51 ms | 18,93 ms | 191,71 ms |
| 5 ms | Após 75 ms | 480 | 87,56 ms | 12,26 ms | 304,57 ms |
| 50 ms | Imediato | 240 | 96,62 ms | 19,01 ms | 69,83 ms |
| 50 ms | Após 15 ms | 240 | 93,13 ms | 10,68 ms | 39,51 ms |
| 5 ms | Imediato | 240 | 82,08 ms | 11,77 ms | 171,25 ms |
| 5 ms | Após 15 ms | 240 | 38,09 ms | 10,46 ms | 179,32 ms |

**Mantivemos o processamento imediato.** A janela de 75 ms atrasou a
limpeza nos dois ritmos. Na série rápida com essa janela, um comando SQL
levou 205,28 ms. Com 15 ms, a maior espera pela conexão passou de 5,02
para 20,63 ms no ritmo rápido e de 13,36 para 27,19 ms no outro. A variação
entre séries limita a atribuição desses picos à janela. Nenhuma variante
encurta a sincronização de uma gravação que já começou.

Além dos 2.400 envios da tabela, houve 480 de referência e 720 de controle.
Nos controles, retivemos a conexão antes do `DELETE`. Com 125 ms a cada
dez remoções, a espera somada em 240 envios caiu de 2.077,22 para 0,62 ms
com a janela de 75 ms. Com 1,25 s só na primeira remoção, houve uma série
por política. O processamento imediato precisou de uma gravação de emergência.
A variante esperou até 678,61 ms sem recorrer à emergência. A simulação
não identifica quem reteve a conexão na prova anterior.

O [registro das 30 séries](benchmarks/2026-12-29-queue-contention-windows.json)
separa os controles. Usamos o mesmo servidor de teste e a mesma versão
do motor da prova anterior. Na instrumentação temporária, medimos do
retorno de `Conn` ao fim de `Scan` ou `ExecContext`, sem incluir `Close`.
Somamos apenas os intervalos que coincidiram com a espera de cada envio.
Cada mensagem chegou uma vez. Todas as filas esvaziaram e os horários
finais conferiram.

### Remoção em lote das pendências

Em 29/12/2026, comparamos `6ebe9af` com a implementação local no Windows.
O motor lê até 16 pendências disponíveis e libera a conexão da fila antes
de gravar no catálogo. Não espera o lote encher. Uma única operação remove
as atividades já salvas, conferindo vínculo, conversa e horário. A inclusão
na fila continua individual, com `synchronous=FULL`.

**Na recuperação de 240 pendências por versão, as gravações de limpeza
caíram de 240 para 18 (92,5% a menos).** Bloqueamos a escrita no catálogo
por 4 s em cada um dos seis grupos de 40 conversas. Após a liberação, a
mediana até a fila esvaziar caiu de 826 para 557 ms (32,6%). Consultamos
a fila a cada 20 ms. Cada grupo exigiu três remoções, de 16, 16 e 8 linhas.
Essa prova registrou atividades localmente, sem enviar mensagens.

Nos envios ao servidor de teste, medimos o retorno após a confirmação.
Cada linha compara 240 envios por versão em grupos de dez, com 650 ms
entre grupos. Na repetição, a versão local começou primeiro.

| Pausa dentro do grupo | Gravações de limpeza, antes e depois | p95 do retorno | Maior retorno |
| --- | ---: | ---: | ---: |
| 50 ms | 240 para 240 | 14,71 para 10,77 ms | 115,74 para 51,46 ms |
| 5 ms | 240 para 238 | 18,38 para 9,24 ms | 50,98 para 72,15 ms |
| 5 ms, repetição | 240 para 239 | 8,61 para 12,55 ms | 22,21 para 55,74 ms |

**Nas duas comparações rápidas, o pior retorno aumentou.** Os picos de
72,15 e 55,74 ms ocorreram na inclusão da pendência, sem espera mensurável
pela conexão. O p95 variou nos dois sentidos. Com a fila quase vazia, o
lote raramente se formou. Os dados não demonstram ganho regular nos envios
nem isolam a causa dos picos.

Também testamos uma consulta específica para remover uma única linha.
Em mais 480 envios por versão com pausas de 5 ms, o p95 foi de 8,96 ms
na base e 9,75 ms nessa variante. O máximo passou de 22,56 para 29,38 ms.
Descartamos a variante.

Nas [24 séries locais](benchmarks/2026-12-29-queue-batch-windows.json),
os 2.400 envios chegaram uma vez cada. Todas as filas esvaziaram, os
horários finais conferiram e não houve gravação de emergência. Em teste
separado, uma falha na terceira de quatro conversas deixou as duas últimas
na fila até a recuperação automática. A limpeza também preservou uma
atualização mais recente e ignorou a confirmação de um vínculo anterior.

Em uma verificação extra no Windows, `TestPendingChatsUnlink/logout`
falhou ao excluir o banco temporário `whatsapp.db`, que ainda estava em uso.
O mesmo erro ocorreu em uma das 35 repetições com `6ebe9af`. Na versão
local, passaram 20 repetições isoladas e mais três rodadas dos testes da
fila. A causa do bloqueio continua em aberto.

### Novos envios durante a recuperação da fila

Em 29/12/2026, no Windows, **o lote de 16 esvaziou a fila mais cedo, mas
aumentou o tempo dos novos envios**. O p95 da chamada completa a `SendText`
subiu de 12,20 para 19,47 ms. O p95 indica o tempo em que 95% dos envios
terminaram. A piora apareceu em 11 dos 12 pares de séries.

Comparamos `6ebe9af` e a versão local em 12 pares de séries. Cada versão
começou seis pares. Cada sessão iniciou com 320 pendências distintas.
Com 304 ainda na fila, fizemos 40 envios para outras 40 conversas no
servidor de teste, com pausa de 5 ms após cada retorno. Todos os 960
envios terminaram antes da última remoção das pendências iniciais.

| Medida | Remoção individual | Lote de até 16 |
| --- | ---: | ---: |
| Mediana até remover as 320 pendências iniciais | 1.565 ms | 1.349 ms |
| Mediana até esvaziar a fila, incluindo os novos envios | 1.770 ms | 1.507 ms |
| Comandos de remoção por série | 360 | 23 |
| Espera total pela conexão em 480 envios | 32,53 ms | 3,62 ms |
| Mediana do envio completo | 6,34 ms | 9,52 ms |
| p95 do envio completo | 12,20 ms | 19,47 ms |
| p95 até a confirmação | 11,21 ms | 18,94 ms |
| p95 entre a confirmação e o retorno | 1,51 ms | 1,52 ms |
| Maior tempo de envio completo | 188,04 ms | 95,78 ms |

Medimos o esvaziamento desde o início da recuperação até o retorno do
`DELETE` correspondente. A mediana até a fila vazia caiu 14,9%. Uma
única espera de 23,42 ms pesou no total da versão anterior. Os percentis
das etapas não se somam. Mesmo excluindo o primeiro envio de cada série,
o p95 do envio completo subiu de 11,04 para 17,37 ms.

**Onde o envio demorou mais.** Em outras 18 séries, repetimos a carga
com marcações por etapa e um lote experimental de quatro. Rodamos as seis
ordens possíveis das três versões. Cada coluna reúne 240 envios.

| p95 por etapa | Individual | Lote de 16 | Lote de 4 |
| --- | ---: | ---: | ---: |
| Aplicar a regra de mensagens temporárias | 4,85 ms | 7,96 ms | 9,20 ms |
| Início de `SendMessage` até o registro no servidor local | 8,20 ms | 11,33 ms | 10,54 ms |
| Registro até a confirmação no motor | 0,55 ms | 0,55 ms | 0,53 ms |
| Envio completo | 13,26 ms | 18,36 ms | 18,66 ms |

Reduzir o lote para quatro não recuperou o desempenho. O teste localiza
a perda antes da confirmação. O catálogo e o cliente acessam o mesmo
banco da sessão. Ainda falta medir quanto tempo as operações de envio
esperam por esse banco enquanto o catálogo recebe as gravações.

Nas [42 séries](benchmarks/2026-12-29-queue-mixed-windows.json), cada
um dos 1.680 envios chegou uma vez, na ordem prevista. Em cada série,
conferimos 360 horários e a fila vazia. Não houve gravação de emergência
nem aviso de inclusão lenta nos envios. Os testes usaram SQLite com
`synchronous=FULL` e uma conexão na fila. Os tempos são do motor com
servidor local e não incluem HTTP nem a rede do WhatsApp.

### Disputa pelo banco da sessão

Em 29/12/2026, no Windows, **as gravações do catálogo no banco da sessão
atrasaram os novos envios durante a recuperação**. Na versão local, o
SQLite registrou pausas para tentar de novo em 210 dos 240 envios. Essas
pausas ocuparam 41,7% do tempo somado das chamadas a `SendText`.

Para isolar o efeito do arquivo, primeiro demos ao catálogo conexões
próprias no mesmo arquivo. Depois, mantendo as conexões próprias, mudamos
apenas a gravação e a leitura do catálogo para outro arquivo temporário
no mesmo volume. O cliente e as consultas de mensagens temporárias
continuaram no banco original. Cada linha reúne seis séries de 40 envios.

| Limpeza da fila | Banco do catálogo | Envios com espera | Mediana do envio | p95 do envio |
| --- | --- | ---: | ---: | ---: |
| Individual | Mesmo arquivo e conexões compartilhadas | 175 de 240 | 18,39 ms | 97,79 ms |
| Individual | Mesmo arquivo e conexões próprias | 171 de 240 | 15,71 ms | 80,14 ms |
| Individual | Arquivo separado e conexões próprias | 0 de 240 | 5,36 ms | 26,54 ms |
| Lote de 16 | Mesmo arquivo e conexões compartilhadas | 210 de 240 | 25,62 ms | 96,22 ms |
| Lote de 16 | Mesmo arquivo e conexões próprias | 202 de 240 | 30,21 ms | 169,81 ms |
| Lote de 16 | Arquivo separado e conexões próprias | 0 de 240 | 5,32 ms | 14,56 ms |

Com lotes de 16 e conexões compartilhadas, houve pausas em 133 envios
ao aplicar a regra de mensagens temporárias e em 177 no processamento do
cliente até o servidor local registrar a mensagem. Os grupos se sobrepõem.
Somamos 1.685,57 ms na primeira etapa e 2.204,75 ms na segunda. O Go não
registrou espera por limite de conexões em nenhum cenário.

**A variação entre séries foi grande.** Com conexões próprias, separar
o arquivo reduziu o p95 do envio nos seis blocos com lotes de 16 e em
cinco dos seis com remoção individual. Com lotes de 16 e conexões
próprias, a mediana até a fila vazia caiu de 7,03 para 5,63 s ao separar
o arquivo. O cenário atual, com conexões compartilhadas, esvaziou a fila
em 5,04 s de mediana. O aumento do p95 observado na prova
anterior ao passar de remoção individual para lote não se repetiu no
cenário compartilhado. A mediana do envio voltou a subir.

Na [prova de 36 séries](benchmarks/2026-12-29-queue-catalog-windows.json),
cada cenário ocupou cada posição uma vez. Repetimos a carga de 320
pendências e 40 novos envios por sessão. Os 1.440 envios terminaram antes
da última remoção das pendências antigas. Cada mensagem chegou uma vez,
na ordem prevista. Conferimos os 360 horários por série, o catálogo
alternativo vazio e a fila vazia. Houve cinco avisos de inclusão lenta
na fila e nenhuma gravação de emergência.

Uma cópia temporária do driver mediu os intervalos de espera no
`busyHandler` do SQLite. Consideramos apenas as pausas identificadas
por contexto e contidas nas etapas de envio. O tempo inclui a retomada
pelo sistema e pode deixar de fora outras esperas. Um bloqueio de teste
programado por 100 ms gerou 81,53 ms de espera observada. A prova não
identifica quem reteve cada bloqueio individual.

O arquivo separado foi apenas um controle. Mover o catálogo exigiria
preservar a exclusão dos dados ao desvincular a sessão.

### Gravação em lote no catálogo

Em 29/12/2026, no Windows, **a mediana até a fila vazia caiu de 3.060
para 709 ms (76,8%)**. O catálogo continua no banco da sessão. Agora o
motor grava até 16 conversas com um único `INSERT`, sem esperar o lote
encher. Um horário mais antigo não substitui um mais recente.

Se uma restrição do banco rejeitar o lote, o motor tenta as conversas em
ordem até a primeira falha. Só remove da fila as que conseguiu salvar.
Em caso de bloqueio ou erro de entrada e saída, mantém o lote pendente
para nova tentativa. A fila preserva o vínculo e a versão de cada registro.
Com 17 conversas, o teste contou duas gravações em cada banco. Ao rejeitar
a terceira de quatro conversas, o teste confirmou as duas primeiras no
catálogo e as demais na fila até a recuperação automática.

Comparamos a versão local anterior, que já removia pendências em lote,
com a nova em oito pares de séries. Cada versão começou quatro pares.
Cada sessão tinha 320 pendências antigas. Após 16 remoções, fizemos 40
envios a outras conversas, com pausa de 5 ms após cada retorno. Os dois
cenários usaram o mesmo arquivo para catálogo e sessão, conexões
compartilhadas e a fila em WAL com `synchronous=FULL`.

| Medida, em 320 envios por versão | Antes | Depois |
| --- | ---: | ---: |
| Mediana até remover as 320 pendências antigas | 2.743 ms | 271 ms |
| Mediana até a fila vazia | 3.060 ms | 709 ms |
| Comandos de gravação no catálogo | 2.880 | 429 |
| Comandos de remoção na fila | 184 | 429 |
| Envios com espera detectada no SQLite da sessão | 202 | 84 |
| Mediana do envio completo | 10,37 ms | 6,82 ms |
| p95 do envio completo | 42,95 ms | 34,37 ms |
| p99 do envio completo | 114,01 ms | 134,08 ms |
| Maior tempo de envio | 162,37 ms | 212,18 ms |
| p95 após a confirmação | 3,15 ms | 4,67 ms |

A fila esvaziou mais cedo nos oito pares. O p95 do envio caiu em cinco.
Com a recuperação mais rápida, os novos envios saíram da fila em lotes
menores e mais frequentes. As 320 novas atividades exigiram 24 comandos
de remoção antes e 269 depois. A espera somada pela conexão da fila
passou de 12,23 para 62,37 ms.

**O primeiro envio demorou mais em sete dos oito pares.** Na versão
anterior, os 320 envios terminaram antes da recuperação das pendências
antigas. Na nova, apenas 56 terminaram nesse intervalo. Comparando em
cada par os envios de mesma posição iniciados durante a recuperação nas
duas versões, restaram 61 por versão. Nesse recorte, a mediana caiu de
11,23 para 9,65 ms e o p95 subiu de 111,84 para 134,08 ms.

Nos três controles abaixo, medimos mais quatro pares por controle, com
160 envios por versão em cada um. As duas primeiras colunas de tempos
são medianas do primeiro envio. O aviso informa que a conversa ainda
não tem um prazo de mensagens temporárias observado.

| Início dos envios | Duração do primeiro envio, antes e depois | Tempo no aviso inicial | p95 após a confirmação |
| --- | ---: | ---: | ---: |
| Após 16 remoções | 112,70 para 137,48 ms | 85,21 para 119,22 ms | 5,69 para 7,51 ms |
| Após 50 ms de recuperação | 114,93 para 170,16 ms | 92,43 para 134,70 ms | 9,18 para 16,16 ms |
| Após 16 remoções, com registro de inicialização | 16,95 para 19,61 ms | 0,26 para 0,27 ms | 5,95 para 9,86 ms |

O último controle emitiu um registro de nível `info` antes da carga,
como na inicialização do servidor. A demora no aviso praticamente
desapareceu. O teste não isolou a causa interna desse custo. O p95 após
a confirmação aumentou nos três controles. Tanto o p95 da espera pela
conexão da fila quanto o da inclusão da pendência subiram nessa etapa.

Nas [40 séries no servidor local](benchmarks/2026-12-29-queue-catalog-batch-windows.json),
cada um dos 1.600 envios chegou uma vez, na ordem esperada. Em cada
série, os 360 horários conferiram e a fila esvaziou. Não houve avisos de
inclusão lenta nem gravações de emergência. Os tempos variaram entre as
séries e não incluem HTTP nem a rede do WhatsApp.

### Espera após a confirmação do envio

Em 29/12/2026, no Windows, **o p95 do retorno após a confirmação caiu
de 15,93 para 13,19 ms** em 640 envios misturados à recuperação da fila.
Houve melhora em seis dos oito pares de séries. O maior tempo desse
trecho caiu de 69,56 para 39,47 ms.

A versão local mantém a inclusão imediata e a sincronização completa
em disco. Quando o catálogo salva todas as conversas de um lote de
menos de 16 e o comando de remoção tem sucesso, o trabalhador espera
32 ms antes de ler o próximo lote. A conexão fica livre nesse intervalo.
Novos envios não reiniciam o prazo. O primeiro envio após um período
ocioso e a sequência de lotes cheios continuam sem pausa. A espera
termina se o vínculo for cancelado ou a sessão for encerrada.

Na comparação final, cada versão começou quatro pares. Cada sessão
iniciou com 320 pendências antigas. Após as primeiras 16 remoções, o
servidor de teste recebeu 40 envios a outras conversas, com pausa de
5 ms após cada retorno. Emitimos o registro de inicialização antes da
carga. A versão anterior já gravava e removia em lotes de até 16.

| Medida em 320 envios por versão | Antes | Depois |
| --- | ---: | ---: |
| Espera acumulada pela conexão da fila | 422,73 ms | 270,08 ms |
| Parte dessa espera simultânea à remoção | 362,66 ms | 246,14 ms |
| Tempo acumulado de inclusão, com sincronização | 1.640,71 ms | 1.479,38 ms |
| Sincronização do WAL dentro da inclusão | 1.429,94 ms | 1.293,39 ms |
| p95 desde a confirmação até o retorno | 15,93 ms | 13,19 ms |
| p95 do envio completo | 88,66 ms | 60,67 ms |
| Mediana até a fila vazia, desde o início da recuperação | 1.516 ms | 1.196 ms |
| Mediana da limpeza restante depois do último envio | 30,65 ms | 37,93 ms |

A limpeza restante demorou mais. Nos 187 envios por versão que
começaram nas mesmas posições após a recuperação das pendências antigas,
o p95 após a confirmação também subiu um pouco, de 14,12 para 14,38 ms.
A espera somada pela conexão nesse recorte caiu de 210,39 para 137,06 ms.

**Escolha do intervalo.** Em três comparações preliminares, alternamos
seis ordens de três versões. Adiar a remoção de uma linha quando a sessão
estava ocupada piorou o p95 da carga completa após a confirmação. Dar
prioridade ao envio inclusive em lotes cheios reduziu esse p95, mas
atrasou a recuperação das pendências antigas. Na comparação entre
intervalos aplicados só após lotes incompletos, o p95 da carga completa
ficou em 18,73 ms sem intervalo, 18,22 ms com 16 ms e 15,15 ms com
32 ms. Nessa comparação, a mediana para remover as 320 atividades
antigas subiu de 479 para 690 ms com o intervalo de 32 ms. Na prova
final, caiu de 652 para 584 ms.

**Controle com a fila vazia no início dos envios.** Mantivemos o ritmo
e a instrumentação. A única mudança na carga foi iniciar a sessão com
16 pendências, todas removidas antes do primeiro envio. Nos oito
primeiros pares, o p95 após a confirmação subiu de 8,19 para 14,20 ms.
O p95 da sincronização do WAL da fila subiu de 6,05 para 11,85 ms.
A espera total pela conexão caiu de 164,98 para 139,75 ms.

Por causa da piora, repetimos a comparação em mais 16 pares, invertendo
a ordem inicial das versões na metade deles. Nesse segundo controle,
o p95 após a confirmação caiu de 19,88 para 17,30 ms. O p99 subiu de
45,62 para 48,09 ms.

| Controle completo, 960 envios por versão | Antes | Depois | Pares com melhora |
| --- | ---: | ---: | ---: |
| Espera acumulada pela conexão | 949,97 ms | 644,27 ms | 22 de 24 |
| p95 após a confirmação | 16,64 ms | 16,28 ms | 14 de 24 |
| p95 do envio completo | 80,31 ms | 74,15 ms | 15 de 24 |
| Mediana até a fila vazia | 1.123 ms | 840 ms | 21 de 24 |
| Mediana da limpeza restante após o último envio | 18,97 ms | 37,68 ms | 5 de 24 |

No controle completo, as gravações no catálogo caíram de 952 para
390. O maior tempo de envio completo subiu de 266,27 para 272,22 ms.
A queda da espera pela conexão foi mais consistente que a do p95
após a confirmação. A sincronização do WAL faz parte do tempo de
inclusão. O tempo de remoção simultâneo à espera pela conexão já
está incluído nessa espera. Os percentis usam o posto mais próximo.

As [118 séries locais](benchmarks/2026-12-29-queue-postack-windows.json)
somaram 4.720 envios a um servidor simulado. Conferimos os IDs na
ordem esperada, os horários de cada conversa e a fila vazia ao final.
Uma divergência proposital de IDs foi detectada fora dessas séries.
Houve dois avisos de inclusão acima de 100 ms, um na variante
`yield` e outro na base do controle. Nenhuma inclusão falhou.

O teste `TestPendingChatBurst` falhou antes da mudança e passou
com a pausa limitada a 32 ms. As suítes com e sem `-race` passaram
no Windows e no Linux via WSL. Na primeira execução com `-race`
no Windows, a requisição de `TestDeleteSessionAfterRestart` excedeu
o prazo. Esse teste não envia mensagens. Passou três vezes isolado e
na repetição completa com `-p 1`, sem aumento do prazo.

### Atraso do catálogo com envios espaçados

Em 29/12/2026, no Windows, a pausa de 32 ms após um lote incompleto
atrasou a última atualização do catálogo sobretudo com intervalos de
5 e 20 ms. Com 50 e 100 ms, a diferença entre as medianas
ficou abaixo de meio milissegundo e as duas versões fizeram o mesmo
número de gravações.

Medimos do retorno de `SendText` até o comando de gravação do catálogo
terminar com sucesso. A remoção da fila ocorre depois. A listagem já
combina os dados dos dois bancos, então esse atraso não indica por
quanto tempo a conversa fica ausente da API.

| Intervalo após o retorno | Mediana sem pausa | Mediana com pausa | Pares em que a pausa atrasou o catálogo |
| --- | ---: | ---: | ---: |
| 5 ms | 5,65 ms | 23,80 ms | 24 de 24 |
| 20 ms | 4,84 ms | 12,92 ms | 22 de 24 |
| 50 ms | 4,92 ms | 5,35 ms | 13 de 24 |
| 100 ms | 5,01 ms | 4,94 ms | 10 de 24 |

Com a pausa, a espera mediana até começar o último comando SQL foi
de 16,36 ms e 7,81 ms nos intervalos de 5 e 20 ms. Sem a pausa, as
duas medianas ficaram em zero na resolução do relógio. O comando em
si teve mediana entre 4,59 e 5,53 ms nessas quatro condições. O maior
atraso típico ocorreu antes de iniciar a gravação.

Nos intervalos curtos, a pausa permitiu juntar mais conversas por
comando. Com 20 ms, a última atividade entrou junto com outras em
17 das 24 séries com pausa. Nesse ritmo, a mediana de espera pelo
catálogo considerando todos os envios foi de 25,24 ms com pausa e
4,81 ms sem pausa.

| Intervalo | Comandos no catálogo sem e com pausa | p95 de `SendText` sem e com pausa | Pares com p95 menor usando a pausa |
| --- | ---: | ---: | ---: |
| 5 ms | 478 e 148 | 12,54 e 10,70 ms | 8 de 24 |
| 20 ms | 480 e 315 | 9,63 e 10,65 ms | 3 de 24 |
| 50 ms | 480 e 480 | 11,22 e 10,32 ms | 11 de 24 |
| 100 ms | 480 e 480 | 10,50 e 7,44 ms | 15 de 24 |

O p95 agrupado de envio caiu com 5 ms de intervalo, mas a melhora
apareceu em apenas oito pares. Com 20 ms, o p95 subiu em 21 pares.
Os picos variaram entre séries. O maior atraso da última atividade
foi de 236,16 ms na rodada 16, com intervalo de 20 ms e sem pausa.
A remoção do lote anterior terminou 150,67 ms após o último retorno.
O comando final começou aos 152,20 ms e levou 83,96 ms. Mantivemos
essa série. A causa do pico não foi isolada.

**Como foi a prova.** Usamos o mesmo binário instrumentado, com um
processo por série e a sincronização completa nos dois bancos. A única
diferença entre as versões foi ativar ou desativar a pausa. Cada série
começou após a remoção de 16 pendências de aquecimento e fez 20 envios
a conversas distintas no servidor local. As 24 rodadas percorreram as
24 ordens dos quatro intervalos. Cada versão começou 12 pares por ritmo.
A primeira tabela usa a última atividade de cada série. A segunda usa
480 envios por versão e intervalo, sem o aquecimento. O p95 agrupado
e o p95 de cada série usam o posto mais próximo.

Nos [3.840 envios simulados](benchmarks/2026-12-29-queue-spaced-windows.json),
o servidor confirmou os IDs na ordem esperada, sem duplicações.
Conferimos o horário de cada conversa, a última linha diretamente no
catálogo e a fila vazia ao fim de cada série. Não houve gravações de
emergência nem avisos de inclusão lenta na fila. As duas variantes
passaram com `-race` antes da coleta sem o detector.
Fora da coleta, o teste detectou tanto uma divergência na lista de IDs
quanto uma diferença de 1 ms no horário esperado da última atividade.

### Pausas de 16 e 32 ms na fila

Em 29/12/2026, no Windows, a pausa de 16 ms antecipou a última
atualização do catálogo em 67 dos 96 pares de séries. O p95 do envio
completo piorou em 59 pares. Os comandos de gravação no catálogo para
as conversas novas passaram de 1.550 para 2.540, aumento de 63,9%.
**Recomendamos manter os 32 ms** para preservar o tempo de envio e
reduzir as gravações. A comparação não alterou o motor.

**Última atividade no catálogo.** Mediana do tempo entre o retorno de
`SendText` e a conclusão da gravação da última conversa de cada série.
O tempo até remover a pendência foi medido separadamente. A listagem
já consulta a fila e o catálogo.

| Fila no primeiro envio | Intervalo | Pausa de 32 ms | Pausa de 16 ms | Pares com menor atraso usando 16 ms |
| --- | ---: | ---: | ---: | ---: |
| Vazia | 5 ms | 26,46 ms | 21,07 ms | 17 de 24 |
| Vazia | 20 ms | 32,52 ms | 21,63 ms | 21 de 24 |
| Em recuperação | 5 ms | 28,72 ms | 19,41 ms | 14 de 24 |
| Em recuperação | 20 ms | 24,39 ms | 21,36 ms | 15 de 24 |

**Retorno dos envios.** O p95 considera os 960 envios de cada condição.
A contagem de pares compara o p95 das duas séries de 40 envios em cada
rodada. A última coluna conta os comandos de gravação das conversas novas
no catálogo, sem as atividades usadas para preparar a fila.

| Fila no primeiro envio | Intervalo | p95 com 32 ms | p95 com 16 ms | Pares com p95 menor usando 16 ms | Comandos com 32 e 16 ms |
| --- | ---: | ---: | ---: | ---: | ---: |
| Vazia | 5 ms | 20,28 ms | 23,16 ms | 9 de 24 | 285 e 470 |
| Vazia | 20 ms | 17,93 ms | 24,10 ms | 8 de 24 | 591 e 957 |
| Em recuperação | 5 ms | 23,27 ms | 22,82 ms | 9 de 24 | 200 e 322 |
| Em recuperação | 20 ms | 23,59 ms | 27,15 ms | 11 de 24 | 474 e 791 |

Com a fila em recuperação e intervalo de 5 ms, o p95 agrupado do envio
caiu 0,45 ms com a pausa menor. A melhora ocorreu em nove dos 24 pares.
Nos outros três cenários, o p95 agrupado aumentou. A mediana do tempo
desde o início da recuperação até a última remoção aumentou nos quatro
cenários. Esse tempo inclui as pausas entre envios.

**Recuperação.** Cada série começou com 16 ou 320 atividades antigas.
O servidor simulado recebeu 40 novos envios a conversas distintas depois
da primeira remoção de 16. No primeiro cenário, a fila já estava vazia.
No segundo, conferimos que o primeiro envio começou com a recuperação
ainda em curso. Dos 3.840 envios desse segundo cenário, 1.135 começaram
antes da última remoção das atividades antigas.

Os 20 lotes antigos de 16 conversas estavam cheios. A espera só começa
após um lote incompleto, por isso a diferença no tempo de remover as
320 atividades antigas não mede o efeito da pausa. O maior envio com
16 ms levou 377,09 ms. Ele começou durante a recuperação e 374,28 ms
se passaram antes da confirmação.

Para comparar o restante das séries iniciadas com 320 pendências, usamos
os envios que começaram nas mesmas posições após a recuperação nas duas
versões. Com intervalo de 5 ms, foram 579 por versão. Reduzir a pausa
baixou o p95 até o catálogo de 57,74 para 32,42 ms e elevou o p95 de
envio de 16,65 para 19,83 ms. Com 20 ms, foram 733 por versão. O p95 até
o catálogo caiu de 54,65 para 35,01 ms e o de envio subiu de 18,39 para
24,64 ms. Os demais envios continuam nos totais.

**Controles.** Um único binário de teste alternou as pausas. Cada série
rodou em um processo novo. Os intervalos de 5 e 20 ms começaram no retorno
do envio anterior. As 24 rodadas percorreram as 24 ordens dos quatro
cenários. Cada pausa iniciou 12 pares por cenário. Mantivemos todas as
séries e a sincronização completa em disco nos dois bancos.

Nos [7.680 envios simulados](benchmarks/2026-12-29-queue-intervals-windows.json),
os IDs chegaram na ordem esperada, sem duplicações. Conferimos os horários,
a última atividade diretamente no catálogo e a fila vazia ao final de cada
série. Não houve gravação de emergência. Na rodada 16, com 320 pendências,
intervalo de 5 ms e pausa de 32 ms, uma inclusão de 102,43 ms gerou o
único aviso de gravação lenta.

As duas pausas passaram no teste com relógio virtual. Os quatro testes
de concorrência com `-race` cobriram as duas pausas e os dois tamanhos
iniciais da fila com intervalo de 5 ms. A coleta rodou sem o detector.
Os controles negativos detectaram a divergência de IDs e a diferença
de 1 ms no horário da última atividade.

### Revisão da fila com 32 ms

Em 29/12/2026, na árvore local sobre `6ebe9af`, o teste
`TestSendReturnsBeforeChatWrite` rodou no Windows com Go 1.27.4 e
`-race`. Ele mantém o catálogo bloqueado e mede o retorno após a
confirmação do servidor simulado. Na execução com outras suítes em
andamento, o retorno levou 648,30 ms. O aviso de gravação da pendência
registrou 646,26 ms dentro desse intervalo. O teste falhou com o limite
de 100 ms. Na repetição, passou com 7,07 ms.

O limite, a sincronização completa em disco e a pausa de 32 ms foram
mantidos. A pausa ocorre na tarefa de atualização do catálogo. As duas
observações não permitem atribuir a causa do pico nem estimar sua frequência.

### Recuperação e leitura durante gravações no Windows

Em 29/12/2026, a prova `TestSentChatSurvivesExit` passou a encerrar
o processo sem fechar o SQLite em dois pontos. Primeiro, com a atividade
na fila antes de persistir o catálogo. Depois, com o catálogo confirmado
e a versão correspondente ainda na fila. Em ambos os casos, a reabertura
recuperou uma conversa com o horário original e zerou a fila.

No Windows com Go 1.27.4, a listagem durante uma escrita bloqueada
levou 147,36 ms e 104,77 ms em duas falhas do teste com limite de 100 ms.
Em quatro leituras instrumentadas, os tempos totais foram 0,86, 0,78,
51,28 e 110,24 ms. Na última leitura, a consulta ao catálogo consumiu
109,16 ms. Em uma prova temporária com três conexões preparadas, as
seis leituras ficaram entre 1,51 e 6,86 ms. A carga variou entre séries.
Essas amostras servem para diagnóstico e não estimam o ganho em produção.

Na primeira conexão da sessão, o motor agora prepara até três conexões
para o catálogo. Na abertura do banco, as três tabelas são criadas em
uma transação. A abertura de uma sessão independente havia levado o
teste de isolamento a 1,096 s com limite de 1 s. A escrita da fila
continua síncrona e a pausa do consumidor continua em 32 ms.

Com outras suítes em execução, o isolamento passou cinco vezes.
O retorno do envio após a confirmação levou 50,49, 18,33, 24,23,
351,54 e 3,98 ms. A quarta medição falhou. A fila registrou 350,03 ms
na gravação. Preparar as leituras não elimina picos de escrita.

Na repetição separada das demais suítes do Zylpher, os dois testes
passaram nas cinco repetições no Windows. O retorno após a confirmação
levou 14,45, 24,45, 3,67, 5,55 e 8,27 ms. Cada listagem terminou antes
de 100 ms e cada abertura independente antes de 1 s. O teste manteve
o catálogo bloqueado durante o envio e a listagem, confirmou que a fila
zerou após o desbloqueio e verificou que o servidor recebeu um único envio.

Para reproduzir a série local, use o comando abaixo.

```sh
go test -mod=readonly -count=5 -v -run '^(TestPoolBusyDatabaseIsLocal|TestSendReturnsBeforeChatWrite)$' ./internal/engine
```

### Gravação da pendência no Windows em 30/12/2026

Nenhuma das **3.200 gravações** ultrapassou 100 ms. O máximo foi
62,28 ms. O pico anterior de 350,03 ms não se repetiu nesta amostra.
Sua causa e sua frequência continuam indeterminadas.

O [teste de gravação](../internal/engine/whatsapp_pending_load_test.go)
mediu cada chamada a `enqueue` no Windows nativo amd64, com Intel Core
Ultra 7 155U. O SQLite manteve `synchronous=FULL` nos dois cenários.
Após preparar 32 conversas sintéticas, o teste alternou entre elas
por 320 gravações em cada série. Ao final, conferiu a última versão
de cada conversa. As dez séries passaram.

| Escritor adicional | Série | p50 (ms) | p95 (ms) | p99 (ms) | Máximo (ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| Sem | 1 | 7,661 | 19,78 | 26,33 | 36,79 |
| Sem | 2 | 7,685 | 17,58 | 22,96 | 24,31 |
| Sem | 3 | 9,302 | 20,19 | 51,70 | 62,28 |
| Sem | 4 | 8,003 | 18,69 | 23,43 | 23,64 |
| Sem | 5 | 7,114 | 17,27 | 21,85 | 22,96 |
| Com `Sync` | 1 | 8,046 | 18,10 | 21,07 | 23,16 |
| Com `Sync` | 2 | 6,494 | 16,87 | 20,22 | 22,16 |
| Com `Sync` | 3 | 6,400 | 18,03 | 43,57 | 51,98 |
| Com `Sync` | 4 | 4,371 | 12,97 | 16,72 | 19,25 |
| Com `Sync` | 5 | 5,435 | 14,46 | 20,47 | 24,25 |

O escritor adicional gravava blocos de 64 KiB em outro arquivo no mesmo
volume e chamava `Sync` após cada gravação. A mediana dos cinco p95 foi
18,69 ms sem esse escritor e 16,87 ms com ele. As séries rodaram em
blocos e a máquina podia ter outras cargas. A diferença observada não
permite concluir que a concorrência acelera a fila.

A medição inclui a obtenção da conexão e a gravação durável. Ficam
fora do intervalo a rede, a confirmação do envio, a pausa de 32 ms,
a atualização do catálogo e a remoção da pendência.
Para repetir a medição no Windows, use o comando abaixo.

```sh
go test -mod=readonly -run '^$' -bench '^BenchmarkPendingCommit$' -benchtime=320x -count=5 ./internal/engine
```

### Duração das gravações e sincronização do disco na v1.5.0

No Windows, com Go 1.27.4 e Intel Core Ultra 7 155U, repetimos a prova com
1.200 gravações por série para atravessar mais de um ciclo curto do banco.
O mesmo processo usou SQLite com WAL e sincronização completa. Havia outras
tarefas no computador. A primeira rodada de diagnóstico foi interrompida
porque o próprio teste perdia o sinal de encerramento do escritor auxiliar.
O teste agora fecha o canal e aguarda a conclusão. Descartamos a rodada
interrompida. Uma rodada seguinte de 7.200 gravações passou na conferência
das versões e voltou a mostrar picos. Em uma série com carga houve 44
gravações acima de 100 ms. Durante o pico de 327,6 ms, uma chamada de
`Sync` em outro arquivo durou 364,1 ms. A sobreposição não determina a causa.

Em uma medição separada com rastreamento do Go, registramos todas as
4.800 gravações abaixo. O tempo acumulado de espera por uma conexão
do banco foi zero nas quatro séries.

| Escritor adicional | Série | p50 (ms) | p95 (ms) | p99 (ms) | Máximo (ms) | Acima de 100 ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Sem | 1 | 6,163 | 19,94 | 31,08 | 321,0 | 2 |
| Sem | 2 | 6,582 | 23,07 | 35,67 | 246,2 | 2 |
| Com | 1 | 7,964 | 23,64 | 39,55 | 50,96 | 0 |
| Com | 2 | 5,755 | 18,60 | 28,85 | 128,6 | 1 |

O perfil de espera em chamadas ao sistema registrou 38,86 s acumulados em
`enqueue` e 37,48 s no caminho de sincronização do SQLite no Windows
(`FlushFileBuffers`). São totais por pilha que podem se sobrepor. O rastreio
mostra onde a execução espera pela gravação durável. Não atribui uma causa
ao pico histórico de 350,03 ms. Esse pico também não é um motivo para
confirmar uma gravação antes de o disco responder. Mantivemos `FULL` e
a pausa de 32 ms do consumidor.

Para repetir a medição, use uma pasta temporária privada em `data` e
guarde os arquivos de rastreamento fora da publicação.

```sh
go test -mod=readonly -run '^$' -bench '^BenchmarkPendingCommit$' -benchtime=1200x -count=2 -trace data/fila.trace -o data/fila.test ./internal/engine
go tool trace -pprof=syscall data/fila.trace > data/fila.pprof
go tool pprof -top -cum data/fila.pprof
```

## Operações do comparativo

| Cenário | Zylpher | WAHA GOWS | Evolution API Baileys |
| --- | --- | --- | --- |
| Listar sessões com instâncias vazias ou uma sessão ativa | `GET /sessions` | `GET /api/sessions?all=true` | `GET /instance/fetchInstances` |
| Consultar o estado de uma sessão ativa | `GET /sessions/{session}` | `GET /api/sessions/{session}` | `GET /instance/connectionState/{session}` |
| Listar os mesmos grupos de teste | `GET /sessions/{session}/groups` | `GET /api/{session}/groups?exclude=participants` | `GET /group/fetchAllGroups/{session}?getParticipants=false` |

As rotas de grupos podem buscar, armazenar e serializar metadados diferentes.
Por exemplo, o GOWS consulta seu motor de grupos e a implementação Baileys
da Evolution API também resolve fotos dos grupos. O comparativo mede a
operação pública inteira, incluindo esse trabalho. O script exige os mesmos
JIDs e nomes em todas as respostas e registra o tamanho mediano dos corpos.
[Sessões do WAHA](https://waha.devlike.pro/docs/how-to/sessions/) ·
[Grupos do WAHA](https://waha.devlike.pro/docs/how-to/groups/) ·
[Listagem do GOWS](https://github.com/devlikeapro/waha/blob/core/src/core/engines/gows/session.gows.core.ts) ·
[Instâncias da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/main/src/api/routes/instance.router.ts) ·
[Listagem de grupos da Evolution API](https://github.com/evolution-foundation/evolution-api/blob/main/src/api/integrations/channel/whatsapp/whatsapp.baileys.service.ts)

## Como reproduzir

1. Inicie instâncias de teste dos três produtos no mesmo host, com o mesmo
   protocolo e portas distintas. Anote CPU, memória, sistema, versão ou
   digest de cada produto, motor ativo e configuração de armazenamento e
   cache. Para sessões, use uma lista vazia ou uma única sessão ativa com o
   mesmo nome nos três motores. Para grupos, use uma conta dedicada
   pareada em cada motor, com o mesmo nome de sessão e um conjunto pequeno
   e estável de grupos.
2. Configure `ZYLPHER_API_KEY`, `WAHA_API_KEY` e `EVOLUTION_API_KEY` no
   ambiente do cliente. Para o WAHA, forneça a chave original se o servidor
   estiver configurado com um hash. [Autenticação do WAHA](https://waha.devlike.pro/docs/how-to/security/)
3. Execute o script com Python 3 e as versões usadas. As portas abaixo são
   exemplos. Para sessões ativas, acrescente `--paired --session default`
   com o nome comum. Use `session-status --session default` para consultar
   o estado individual ou `groups --session default` para listar grupos.

```sh
python scripts/benchmark.py sessions \
  --target zylpher http://127.0.0.1:7360 e506263 \
  --target waha-gows http://127.0.0.1:3000 VERSAO_WAHA \
  --target evolution-baileys http://127.0.0.1:8080 VERSAO_EVOLUTION
```

Com um alvo, a saída é uma linha de base. Com os três, é um comparativo.
O [script](../scripts/benchmark.py) roda três rodadas, alterna a ordem dos
motores e mede uma requisição de cada vez até a leitura do corpo HTTP.
Para sessões, usa 30 requisições de aquecimento e 300 medições por motor
em cada rodada. Para grupos, usa duas de aquecimento e dez medições por
rodada, com uma pausa de um segundo entre as chamadas. Nesse cenário,
o p99 corresponde à maior das 30 observações e indica a cauda da amostra.
HTTP diferente de 200, formato inválido, estado inesperado ou grupos
divergentes interrompem a rodada. A saída JSON inclui versões, operação, amostras, percentis e
tamanhos de resposta. Chaves, JIDs, nomes e corpos ficam fora do relatório.

## Como registrar novas provas

Registre no roadmap o que foi entregue, o commit, os testes, a prova real,
as pendências e o próximo passo. Atualize o resumo do README quando uma
entrega for publicada ou uma comparação reproduzível estiver disponível.
Para cada resultado de desempenho, mantenha a data, o ambiente, as versões,
o cenário, o número de amostras, os percentis e incidentes da rodada.

Quando o Zylpher for mais rápido, informe em qual operação, sob quais
condições e qual foi a redução percentual de p95 frente a cada concorrente.
Resultados inferiores orientam a próxima otimização e uma nova rodada.
Para mensagens, registre em séries distintas a resposta HTTP, a entrega
no destinatário e a chegada do webhook.
