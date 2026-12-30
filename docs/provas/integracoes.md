# Integrações testadas em 30/12/2026

## Ambiente e resultado

Laboratório descartável em WSL 2, com PostgreSQL 16, Redis e rede limitada ao loopback. Usamos serviços reais e dados artificiais. Nenhuma conta real ou aparelho participou. O limite HTTP 429 foi injetado no transporte do teste antes do primeiro envio. Após reabrir o SQLite, o receptor entregou ao serviço e recusou o evento repetido.

| Serviço | Evidência |
| --- | --- |
| Chatwoot 4.21.0-ce | O POST foi aceito e o recibo foi recusado pela Zylpher antes da correção. A versão omite `account_id` na mensagem. A consulta da conversa agora confirma conta, conversa e caixa. Uma citação criada em uma caixa de API descartável foi reconhecida pelo remetente aninhado, enfileirada uma vez em duas consultas e relida até a origem. A prova reutilizável cria só a entrada. A resposta do agente ficou manual para evitar qualquer saída por canal conectado. |
| Typebot 3.21.2 | Fluxo publicado localmente com mensagem, entrada textual e resposta. Dois turnos em uma sessão, com reabertura do banco. |
| Dify 1.11.2 | Chatflow local com início e resposta fixa, sem chamada a modelo externo. Dois turnos com o mesmo identificador de conversa. |
| Whisper local | FFmpeg 8.1 para Windows, CPU e modelo multilíngue tiny. Um áudio OGG/Opus sintetizado com flite foi transcrito após a falha de integridade e a reabertura do receptor. A prova exige que o texto contenha “meeting tomorrow”. Um WAV transmitido com cabeçalho incompleto falhou no ensaio inicial. A validação estrita foi mantida. |

## Recuperação da confirmação no Chatwoot

O teste `TestChatwootCompactReceiptRecovery` usa um servidor simulado.
Ele aceita a mensagem, devolve um recibo sem a conta e responde HTTP 503
na leitura da conversa. O receptor é encerrado e a mesma base é reaberta.

Antes da correção houve um POST e um GET. A nova tentativa parou em
`delivery requires reconciliation`. Depois da correção cada cenário fez
um POST e dois GETs de verificação da conversa. A consulta das respostas
do agente é contabilizada à parte. O recibo só foi confirmado quando conta e caixa
coincidiram. A conta divergente e a caixa divergente foram rejeitadas.
A primeira rodada da CE ocorreu antes da mudança de recuperação. A repetição
com a correção está registrada abaixo.

Também simulamos uma citação enquanto a conferência estava pendente. A
primeira execução avançou o cursor de 32 para 34 e perdeu a resposta.
Agora o cursor espera a confirmação. A citação entra na fila uma vez.
O operador não pode forçar novo envio com `-retry-absent` nessa etapa.

`TestChatwootLocal` reproduziu o aceite indevido de recibo pendente. A
correção recusa indicações de mensagem pendente, privada ou de saída.
O teste mantém a compatibilidade com o formato anterior sem esses campos.

```sh
go test -count=1 -run '^TestChatwootCompactReceiptRecovery$' -v ./cmd/zylpher-webhook-receiver
```

## Repetição com Chatwoot CE após a correção

Em 30/12/2026, a segunda rodada usou Chatwoot 4.21.0-ce, PostgreSQL 16
e Redis 7.4.8 em memória no Ubuntu 24.04 do WSL 2. Os três serviços
compartilharam uma rede com apenas a interface local. A caixa de API,
o contato e o agente eram descartáveis. Nenhuma conta de WhatsApp participou.

1. O [teste do provedor](../../cmd/zylpher-webhook-receiver/provider_live_test.go)
   simulou HTTP 429 antes de enviar e reabriu o SQLite. A CE recebeu um
   POST e devolveu o recibo sem `account_id`. O primeiro GET da conversa
   recebeu HTTP 503 injetado no transporte. Com nova reabertura, o segundo
   GET foi à CE e confirmou conta, caixa e conversa. A repetição do evento
   não gerou outro POST. O teste passou em 4,01 s. O PostgreSQL confirmou
   uma entrada, uma origem, zero mensagens privadas e zero saídas.
2. Uma prova temporária separada criou outra entrada e uma citação real
   do agente na mesma caixa isolada. O receptor consultou duas vezes,
   reabriu o SQLite e enviou uma resposta à rota verificada de um servidor
   HTTP simulado em loopback. Outra reabertura, repetição do evento e
   consulta mantiveram um único retorno. A prova passou em 1,63 s.
   No total, a CE registrou duas entradas de origens distintas e uma saída.
   O teste reutilizável não cria essa citação.

A releitura da origem em conversa longa revelou outra falha. Mesmo após
o recibo inicial, uma origem que passou a indicar `pending` autorizou
uma resposta no motor simulado. O receptor agora verifica o estado nas
duas páginas. O teste abaixo falhou antes da correção e passou depois,
incluindo também o caso `failed`.

```sh
go test -count=1 -run '^TestChatwootLocal$/^AgentReply$/^LongConversation$' ./cmd/zylpher-webhook-receiver
```

Ainda falta a prova com conversa autorizada e confirmação no aparelho.

## Repetir sem conta

Na raiz do projeto, use `go test -count=1 ./cmd/zylpher-webhook-receiver` para os testes com servidores simulados. A suíte cobre respostas ambíguas, reconciliação e recusa da entrega quando a conta ou a conversa divergem.

Para testar voz, instale uma versão do FFmpeg com filtros `whisper`, `flite` e codificador `libopus`. Use o [modelo ggml-tiny.bin](https://huggingface.co/ggerganov/whisper.cpp/blob/main/ggml-tiny.bin) verificado por SHA-256 `be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21`. O repositório não distribui o binário nem o modelo. Defina `ZYLPHER_TEST_WHISPER_MODEL` como o caminho absoluto do arquivo e rode `go test -count=1 -run '^TestLocalSpeech$' ./cmd/zylpher-webhook-receiver`. Sem a variável, somente as guardas locais são testadas.

## Verificação da opção de envio

Com o ambiente de prova preenchido e um servidor HTTP simulado em loopback,
o teste sem a opção de envio foi ignorado e o servidor registrou zero POSTs.
Com a opção, houve um POST e confirmação do recibo. Quando o simulador
repetiu a origem com outro ID na página seguinte, a prova falhou como esperado.
A consulta posterior e a trava de execução foram verificadas localmente.

## Prova com provedor dedicado

**O comando cria dados no provedor e pode gerar cobrança.** Use somente uma aplicação ou caixa de API autorizada e isolada, sem automações, webhooks ou canais externos. Use um terminal dedicado e limpe as variáveis ao concluir. O teste usa evento sintético, banco temporário e resposta ao WhatsApp desativada.

Defina `ZYLPHER_PROBE_PROVIDER`, `ZYLPHER_PROBE_URL` com a origem HTTPS ou HTTP de loopback, e as variáveis da tabela com prefixo `ZYLPHER_PROBE_`. Não reutilize tokens entre destinos.

| Provedor | Variáveis e pré-requisitos |
| --- | --- |
| `chatwoot` | `TOKEN`, `ACCOUNT` e `CONVERSATION` de caixa de API. O teste impede um segundo POST ao provedor. Em recibo sem conta, o resultado esperado é um POST e duas tentativas de GET da conversa, a primeira com 503 simulado. Com conta explícita, são zero consultas de escopo antes da paginação. Confira a origem na página do recibo e na seguinte, depois confirme a unicidade completa no destino. |
| `typebot` | `TYPEBOT_ID` público, URL do viewer e `TOKEN` apenas se necessário. O primeiro turno deve responder e aguardar texto. |
| `dify` | `TOKEN` da aplicação de chat com resposta bloqueante e sem parâmetros obrigatórios. |
| `openai` | `TOKEN` e `MODEL` com suporte a Responses. Gera uma chamada de texto. Não executado nesta rodada. |

```sh
go test -count=1 -run '^TestLiveProvider$' -v ./cmd/zylpher-webhook-receiver -args -zylpher-live-provider
```

Exija PASS no teste individual. Sem a opção `-zylpher-live-provider`, o teste retorna SKIP antes de ler o ambiente, mesmo com as variáveis definidas. Com a opção ativa, a falta de qualquer variável obrigatória resulta em FAIL antes do envio. Em falha após o POST, confira o destino antes de repetir. O teste recomeça com banco novo. Para o aceite final siga o [guia do receptor](../integracoes.md) com uma conversa autorizada. Confira a citação do agente, ausência de retorno para notas privadas, reinício e retorno único ao aparelho original. Teste a transcrição remota com áudio consentido e confira o texto antes de habilitar resposta.
