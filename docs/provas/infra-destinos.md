# Recuperação dos destinos em 30/12/2026

Base local `5d8f7ea`. Go 1.27.4 em Windows amd64. O executável de teste
Linux amd64 foi compilado com `CGO_ENABLED=0`. Os serviços rodaram no
Ubuntu 24.04 pelo WSL, sem Docker, em namespaces temporários de usuário,
rede, processos e montagens. Só havia a interface de loopback.

## RabbitMQ e Kafka reais

Foram usados RabbitMQ 3.12.1, Erlang 25, Apache Kafka 4.2.2 e OpenJDK 21.
Os pacotes temporários foram conferidos pelos hashes do índice do Ubuntu
e da distribuição Apache. Nenhum serviço instalado na máquina foi usado.
O [roteiro](../../scripts/prova_destinos.sh) e o
[teste](../../internal/webhook/brokers_test.go) rodam com as
[instruções de reprodução](../destinos.md#rabbitmq-e-kafka-em-processos-reais).

| Etapa da última execução | RabbitMQ | Kafka |
| --- | --- | --- |
| Processo 1, servidores desligados | 1 falha, 1 pendência | 1 falha, 1 pendência |
| Processo 2, mesmo SQLite | 1 pendência | 1 pendência |
| Após a nova tentativa | 1 repetição, 0 pendências | 1 repetição, 0 pendências |
| Leitura pelo consumidor | 1 mensagem persistente, nenhuma restante | 1 registro no offset 0, limite superior 1 |

O JSON lido em ambos os destinos coincidiu byte a byte com o evento
sintético. Os dois processos de teste passaram em 4,39 s e 1,28 s,
respectivamente. Os tempos excluem a inicialização dos servidores.
A conexão RabbitMQ usou AMQPS. O cliente Kafka usou TLS e SCRAM-SHA-512.
O nó KRaft tinha uma partição e uma réplica. O controlador e a administração
do tópico usaram a rede privada sem TLS.

A prova cobre indisponibilidade antes do primeiro envio e recuperação
após o reinício do entregador. Não mede tolerância à perda de réplicas,
interrupção entre o aceite e a baixa no SQLite nem garantia de entrega única.

## AWS preparada

- [SQS](../destinos.md#fila-de-teste-na-aws) passou em HTTPS local.
  A primeira publicação falhou com a fila ausente. Após criação simulada
  e reabertura do banco houve uma repetição, zero pendências e leitura do
  JSON intacto. O servidor verificou a sequência até a remoção da fila.
- [S3](../armazenamento.md#bucket-de-teste-na-aws) passou em HTTPS local
  nos modos S3 e MinIO. O teste comum verificou os bytes e o SHA-256 após
  a reabertura e expirou uma versão.
- As provas externas `TestLiveAWSSQS` e `TestLiveAWSS3` ficaram em `SKIP`.
  Não houve uso de conta, credencial, fila ou bucket AWS nesta execução.

## Distribuição em paralelo e falha antes do recebimento

Os [dois cenários](../../internal/webhook/destinations_test.go) usam um servidor
HTTPS local. O SQS simulado responde 503 à primeira mensagem e confirma a
segunda. No cenário adicional o servidor recusa a negociação TLS de Socket.IO
e SQS antes de receber qualquer mensagem desses destinos. Cada cópia permanece
na fila. A prova libera as conexões e observa a recuperação.

| Cenário | Falhas TLS | Chamadas HTTP / Socket.IO / SQS | Repetições HTTP / Socket.IO / SQS | Pendências finais |
| --- | --- | --- | --- | --- |
| Apenas o 503 | 0 | 1 / 1 / 2 | 0 / 0 / 1 | 0 |
| Duas recusas TLS e o 503 | 2 | 1 / 1 / 2 | 0 / 1 / 2 | 0 |

Uma falha anterior à chegada da mensagem reproduziu a diferença de contagem
da [execução intermitente](validacao-local.md). A execução antiga não
registrou a negociação TLS. Sua causa específica segue indeterminada.
O teste agora registra quantas negociações começaram, terminaram e falharam.
Os prazos e as contagens exigidas no cenário original foram preservados.

## Encerramento logo após a confirmação

O [teste de encerramento](../../internal/webhook/outbox_test.go) sinaliza a
parada dentro da tentativa e reabre o mesmo SQLite. Antes da correção, o
cancelamento impedia a remoção da cópia já confirmada e o destino recebia
duas chamadas. Depois da correção, nas cinco repetições sem detector de
concorrência houve uma chamada quando o destino confirmou e duas quando a
primeira tentativa terminou sem confirmação. As duas filas terminaram vazias.
O teste cobre o encerramento normal. Ainda há risco de repetição se o
processo cair ou o SQLite falhar entre o aceite externo e a remoção local.

Os três testes passaram cinco vezes com o detector de concorrência em
37,649 segundos no Windows. Cada repetição do cenário original registrou
três negociações concluídas e nenhuma falha TLS. O controle registrou
cinco negociações concluídas, incluindo as duas recusas previstas.

```sh
go test -mod=readonly -race -p 2 -count=5 -run '^(TestDeliveryShutdownAcknowledgement|TestConfiguredFanout(TLSFailure)?)$' -v ./internal/webhook
```

## Regressão local

Passaram no Windows o detector de concorrência e a análise estática.

```sh
go test -p 2 -mod=readonly -count=1 -race ./internal/webhook ./internal/media
go vet -mod=readonly -p 2 ./internal/webhook ./internal/media
```
