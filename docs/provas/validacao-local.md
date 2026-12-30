# Zylpher v1.5.0 em 30/12/2026

A [v1.4.0](../entrega-local.md), commit `5d8f7ea`, preservou 100 operações. O [contrato atual](../cobertura.md) tem 106 em 91 caminhos, além do callback separado. As seis novas operações incluem bloqueio, QR e privacidade, consulta de dois perfis comerciais e resolução de link comercial. O cliente Go foi regenerado.

## Resultados adicionais da v1.5.0

- [Perfil comercial e privacidade](canal-vinculado.md). O servidor de protocolo simulou perfis com horários e categorias. A sessão rejeitou a resposta de um titular diferente, links impróprios e destinos de grupo. Um identificador com sufixo de dispositivo na lista de bloqueios antes permitia responder `blocked=false`. A sessão agora rejeita o registro malformado.
- [Canais e comunidades](../canais-comunidades.md). O cliente de protocolo consultou publicações e atualizações com os cinco tipos de mídia, protegeu mensagens restritas e conferiu a presença e ausência do papel administrativo em comunidade de teste.
- [Painel](../painel.md). Quatro testes do Node e 32 combinações de telas e larguras no Chrome. Uma exportação exige a versão da sessão da página. O painel agora protege a leitura durante troca de vínculo. O [verificador](aparelhos.md) passou com 818 leituras simuladas e permite conferir histórico anterior, contagem de não lidas e reversão da permissão de envio.
- [Chatwoot CE](integracoes.md#repetição-com-chatwoot-ce-após-a-correção). A reabertura do banco após falha 503 na consulta preservou um único envio ao serviço real do laboratório. Uma citação retornou uma vez ao motor simulado. O receptor descarta a autorização para responder quando a origem fica pendente ou falha.
- [Distribuição](infra-destinos.md). Uma recusa de conexão controlada reproduziu o padrão de tentativas adicionais sem chamadas extras na aplicação. A correção do encerramento normal evita reapresentar uma entrega que já recebeu confirmação. Uma interrupção abrupta ainda exige deduplicação no consumidor.
- [Gravação](../desempenho.md#duração-das-gravações-e-sincronização-do-disco-na-v150). Em 4.800 medições com rastreamento, cinco excederam 100 ms. A sincronização em disco concentrou a espera. A pausa de 32 ms e a durabilidade foram mantidas.

## Validação integrada da v1.5.0

No Windows com Go 1.27.4, a suíte comum passou. Na primeira execução
com `-race`, `TestConnectedAfterStopIsNotWorking` capturou um aviso
`WORKING`. O login pode retornar antes do aviso inicial. Havia um intervalo
entre instalar o observador e liberar a conexão em que esse aviso era válido.
O teste isolado passou doze vezes mesmo antes do ajuste.

O teste agora mantém a trava de publicação nesse intervalo e a libera antes
de injetar os eventos tardios. Assim, avisos na fila precisam consultar o
estado após a parada. O código de produção e a janela de 200 ms foram
preservados. Após o ajuste, passaram doze repetições isoladas e a suíte
completa com `-race`. Também passaram `go vet`, `go build` dos comandos e
do cliente, os quatro testes do painel, `scripts/test_benchmark.py`,
o plano e o autoteste de aparelhos e `git diff --check`.
A conferência do OpenAPI preservou os 100 métodos, caminhos e
identificadores anteriores e encontrou 106 métodos públicos gerados.

## Primeira rodada após a v1.4.0

- [Conversas e privacidade](canal-vinculado.md) com favoritos, listas, alertas, contagem contínua e mensagens fixadas no vínculo local. Corrigida a ordenação quando o webhook fica bloqueado. A consulta de bloqueio, a revogação de QR e a alteração de privacidade passaram com transporte sintético.
- [Painel Aurea](../painel.md) com filtros e alertas. Três testes e navegação com dados simulados. O [verificador de aparelhos](aparelhos.md) cobriu 299 consultas simuladas em 13 cenários. A verificação da mensagem temporária exige uma mensagem comum de controle na conversa correta. Uma página incompleta pode deixar a resposta inconclusiva.
- [RabbitMQ e Kafka](infra-destinos.md) em servidores reais, com interrupção e recuperação. SQS e S3 da AWS têm testes opcionais e validação local. O [armazenamento](../armazenamento.md) mantém a prova de MinIO.
- [Chatwoot, Typebot, Dify e Whisper](integracoes.md) com dados artificiais. A resposta do agente foi conferida antes do transporte para o aparelho. Nenhum WhatsApp real foi acionado nesta rodada.
- [Desempenho](../desempenho.md) com 2.700 consultas por motor em sessões vazias. A Zylpher publicada teve o menor p95 nas três séries. No Windows, 3.200 escritas duráveis registraram máximo de 62,28 ms. O pico anterior de 350,03 ms segue sem causa confirmada. A pausa continua em 32 ms.

## Verificações da primeira rodada

No Windows, passaram a suíte normal com `go test -mod=readonly -p 2 -timeout 15m ./...`
e a suíte completa com `go test -race -mod=readonly -p 2 -timeout 15m ./...`.
Na segunda execução, o receptor também usou o modelo Whisper local.
Os pacotes sem alterações puderam reutilizar resultados em cache.

Na execução inicial, `TestConfiguredFanout` registrou uma tentativa extra
em Socket.IO e outra em SQS. Os servidores receberam uma chamada HTTP,
uma de Socket.IO e duas de SQS, como previsto. O teste passou oito vezes
isolado e depois no conjunto. Não houve mudança de limites ou de código na
fila para obter esse resultado. A causa das tentativas extras permanece aberta.

Também passaram `go vet`, a compilação dos comandos e do cliente,
`python -B scripts/test_benchmark.py`, a verificação de espaços do Git,
os três testes do painel, a simulação das 299 leituras e o
plano offline dos aparelhos. O Bash no WSL validou a sintaxe de
`scripts/prova_destinos.sh`. O Git preserva LF nesse arquivo. A prova real
de provedores exige a opção explícita `-zylpher-live-provider`.

Os seis serviços do laboratório foram encerrados. A prova reutilizável não envia a resposta de um atendente. Na [prova de recuperação](integracoes.md#recuperação-da-confirmação-no-chatwoot), a Zylpher recuperou a consulta após um HTTP 503 e a reabertura da base. Houve um único envio. Entregas antigas que ficaram sem recibo ainda exigem conferência no destino.

## Retomada

Conferir o estado do Git e preservar alterações locais. Rodar `go test ./...`, `go test -race -p 2 ./...`, `go vet ./...`, `go build ./cmd/... ./client`, `npm --prefix panel test`, `python -B scripts/prova_aparelhos.py --autoteste` e `git diff --check`. Atualizar as evidências se o código mudar. O teste do modelo local exige a variável documentada no guia.

## Aceite ainda pendente

| Item | Próxima prova |
| --- | --- |
| 3 | [Cloud](cloud.md) com conta habilitada, entrega, resposta, mídia e recibos. O chamado sobre o erro 130497 foi encerrado sem orientação técnica. A liberação continua sem confirmação. |
| 7 | [Dois aparelhos](aparelhos.md), pareamento, retorno, acessibilidade, notificações e virada de 24 horas. |
| 8 | [Integrações](integracoes.md) em conversas autorizadas, OpenAI, mídia de voz autorizada e resposta final no aparelho. |
| 9 e 10 | [SQS e S3 em conta de teste](infra-destinos.md) com recursos descartáveis. |

As 19 linhas da [matriz de paridade](../../ROADMAP.md#matriz-de-paridade-com-o-whatsapp) têm roteiro. O [inventário do canal](canal-vinculado.md) distingue os efeitos locais dos dependentes do adaptador ou do aplicativo oficial. Continuam sem cobertura total, entre outros, contatos sincronizados, transmissão, eventos, chamadas, operações comerciais e regionais. A comparação de sessões vazias não mede conversas pareadas.
