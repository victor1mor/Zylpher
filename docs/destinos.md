# Destinos de eventos

O Zylpher pode enviar o mesmo evento para HTTP, Socket.IO, RabbitMQ,
Amazon SQS e Kafka. Cada destino é opcional. É possível usar os quatro
novos destinos sem ativar o webhook HTTP.

O corpo é o [evento JSON do webhook](../README.md#webhooks). Dados de
autenticação ficam fora do evento. O HTTP continua usando os próprios
`ZYLPHER_WEBHOOK_URL` e `ZYLPHER_WEBHOOK_SECRET` e a assinatura HMAC.

## Configuração

Defina as variáveis de cada destino desejado antes de iniciar o processo.
Deixe o grupo inteiro ausente ou vazio para desativar o destino.
Um grupo incompleto interrompe a inicialização. A conexão com os receptores
é verificada durante a entrega. Uma configuração aceita ainda pode falhar
por credenciais inválidas, ausência de permissão ou indisponibilidade.

Os quatro destinos adicionais exigem TLS. O servidor deve apresentar
certificado válido para o nome usado na conexão. Para uma autoridade
privada, `ZYLPHER_DESTINATIONS_CA_FILE` aceita o caminho de um arquivo PEM
com certificados de confiança adicionais. Esta opção não altera a confiança
do webhook HTTP. Não coloque credenciais nas URLs. Guarde os segredos no
ambiente protegido do serviço e fora do repositório.

### Socket.IO

| Variável | Uso |
| --- | --- |
| `ZYLPHER_SOCKETIO_URL` | Origem HTTPS ou caminho HTTPS do transporte. Exemplo `https://eventos.example.invalid`. |
| `ZYLPHER_SOCKETIO_TOKEN` | Token enviado em `socket.handshake.auth.token`. |

O cliente usa [Engine.IO 4](https://socket.io/docs/v4/engine-io-protocol/)
com WebSocket direto e [Socket.IO 5](https://socket.io/docs/v4/socket-io-protocol/)
no namespace `/`. O caminho padrão é `/socket.io/`. Não há redirecionamento
nem fallback para polling. Cada tentativa abre uma conexão e responde aos
pings do servidor.

O receptor deve validar o token antes de autorizar a conexão. Depois,
deve escutar `zylpher.event` e chamar `ack({ ok: true, id: event.id })`
somente quando tiver aceitado o evento. A confirmação precisa conter
exatamente os campos `ok` e `id`, em qualquer ordem, sem duplicações,
com o mesmo número de pacote e o mesmo identificador. Uma resposta negativa,
inválida ou ausente mantém a cópia na fila.

### RabbitMQ

| Variável | Uso |
| --- | --- |
| `ZYLPHER_RABBITMQ_URL` | URL AMQPS. Exemplo `amqps://broker.example.invalid:5671/trabalho`. Sem caminho, usa o virtual host `/`. |
| `ZYLPHER_RABBITMQ_QUEUE` | Nome da fila existente no virtual host. |
| `ZYLPHER_RABBITMQ_USERNAME` | Usuário com permissão de publicação. |
| `ZYLPHER_RABBITMQ_PASSWORD` | Senha do usuário. |

O produtor usa AMQP 0-9-1 e autenticação PLAIN sobre TLS. Abre uma conexão
por tentativa e publica JSON persistente na exchange padrão com o nome da
fila como chave de roteamento. Use uma fila durável. O Zylpher não cria filas.

A publicação exige [confirmação do broker](https://www.rabbitmq.com/docs/confirms)
e roteamento obrigatório. Uma mensagem devolvida por falta de rota continua
pendente mesmo com confirmação positiva da exchange.

### Amazon SQS

| Variável | Uso |
| --- | --- |
| `ZYLPHER_SQS_QUEUE_URL` | URL HTTPS completa. Exemplo `https://sqs.us-east-1.amazonaws.com/000000000000/events`. |
| `ZYLPHER_SQS_REGION` | Região de assinatura da fila, como `us-east-1`. |
| `ZYLPHER_SQS_ACCESS_KEY_ID` | Identificador da chave com permissão `sqs:SendMessage`. |
| `ZYLPHER_SQS_SECRET_ACCESS_KEY` | Segredo da chave. |
| `ZYLPHER_SQS_SESSION_TOKEN` | Token adicional para credenciais temporárias. Opcional com credenciais permanentes. |

O SDK usa apenas as credenciais indicadas. A origem HTTPS da própria fila
recebe o pedido assinado. Use somente uma origem confiável. Não há consulta
automática ao serviço de metadados nem renovação automática de credenciais.

O corpo de [SendMessage](https://docs.aws.amazon.com/AWSSimpleQueueService/latest/APIReference/API_SendMessage.html)
leva o JSON original no campo `MessageBody`. O Zylpher espera um
identificador de mensagem e o checksum do corpo validado pelo SDK.
Para filas com sufixo `.fifo`, usa o grupo `zylpher` e o SHA-256 do
corpo como identificador de deduplicação. Corpos idênticos dentro da
janela de deduplicação podem resultar em uma única mensagem no SQS.

### Kafka

| Variável | Uso |
| --- | --- |
| `ZYLPHER_KAFKA_BROKERS` | Um ou mais endereços `host:porta` separados por vírgulas. Exemplo `broker.example.invalid:9093`. |
| `ZYLPHER_KAFKA_TOPIC` | Tópico existente. |
| `ZYLPHER_KAFKA_USERNAME` | Usuário SASL SCRAM-SHA-512. |
| `ZYLPHER_KAFKA_PASSWORD` | Senha do usuário. |

O [produtor Kafka](https://pkg.go.dev/github.com/twmb/franz-go/pkg/kgo)
usa TLS em todos os brokers, publica o JSON no valor do registro e espera
confirmação de todas as réplicas em sincronia. O cluster define quantas
réplicas são necessárias. O produtor é reutilizado até o encerramento.

## Persistência e recuperação

Uma única instrução SQLite grava uma cópia por destino ativo em
`<ZYLPHER_DATA_DIR>/webhooks.db`. A gravação é atômica. Cada destino
tem um entregador, um contador de falhas e um prazo de repetição próprios.
A tentativa tem prazo de cinco segundos. Depois de falhar, a cópia
aguarda 1, 2, 4, 8 segundos e assim por diante até o limite de cinco
minutos. Reiniciar preserva os eventos e o próximo prazo. Eventos novos
podem chegar antes de eventos em repetição.

O recebimento pelo broker não garante processamento pelo consumidor.
No encerramento normal, se o destino confirmou o recebimento, o entregador
tem até cinco segundos para remover a cópia no SQLite, mesmo após o sinal de
parada. Sem confirmação, o evento permanece na fila para a próxima execução.
Uma queda abrupta ou falha de gravação após a confirmação ainda pode levar a
repetição. O consumidor deve tolerá-la. O campo `id` isolado não distingue
todas as mudanças de estado de uma mesma sessão.

Desativar um destino preserva as cópias antigas, sem criar cópias novas
para ele. Para retomá-las, restaure a identificação anterior.

| Destino | Identificação da fila local |
| --- | --- |
| HTTP | URL original. |
| Socket.IO | Origem para a URL sem caminho, com `/` ou com `/socket.io/`. Outros caminhos usam a URL configurada. |
| RabbitMQ | Endereço, virtual host e fila. |
| SQS | Região e URL da fila. |
| Kafka | Lista de brokers sem repetições e em ordem alfabética, mais o tópico. |

As credenciais não integram a identificação dos quatro novos destinos.
Alterar a lista de brokers do Kafka cria uma identificação diferente.
Não há migração automática de chaves experimentais antigas.

Use uma única instância do serviço por arquivo SQLite. A exclusão de uma
sessão aguarda as tentativas em andamento e remove as pendências dessa
sessão em todos os destinos, inclusive os desativados. O que já chegou
a um receptor externo permanece sob controle dele.

## Métricas e validação

O endpoint autenticado `/metrics` mantém as métricas `zylpher_webhook_*`
para HTTP. Os demais destinos ativos usam o rótulo `destination`, com
valores `socket.io`, `rabbitmq`, `sqs` e `kafka`.

| Métrica | Significado |
| --- | --- |
| `zylpher_destination_pending` | Cópias aguardando confirmação. |
| `zylpher_destination_delivery_failures_total` | Tentativas com falha neste processo. |
| `zylpher_destination_retries_total` | Novas tentativas neste processo. |
| `zylpher_destination_oldest_pending_age_seconds` | Idade da pendência mais antiga. |

Uma tentativa começa antes de o servidor receber a mensagem. Uma falha de
conexão TLS já conta como falha de entrega. A [prova de recuperação](provas/infra-destinos.md)
compara os contadores da fila com o número de chamadas que chegaram ao servidor.

Execute a suíte local com `go test -mod=readonly -count=1 -race ./internal/webhook`.
Ela usa receptores locais TLS, uma contraparte AMQP de teste e um cluster
Kafka em memória. Cobre falha de gravação durante a distribuição, recusa
de autenticação e de confirmação, falta de rota, interrupção de broker,
erro HTTP 503 e repetição. Esses testes não usam contas nem filas externas.

### RabbitMQ e Kafka em processos reais

A [prova de recuperação](provas/infra-destinos.md) usa um SQLite temporário
e uma rede privada com apenas o loopback. No Linux ou WSL, use Bash, Go,
OpenSSL, iproute2, util-linux com namespaces de usuário habilitados, Erlang
com `epmd` no PATH e Java 21. Indique os diretórios absolutos das duas
distribuições. O roteiro usa os executáveis `sbin/rabbitmq-server` e
`bin/kafka-server-start.sh`. Não informe endereços de serviços existentes.
Execute como usuário comum. O repositório mantém o script em formato LF, inclusive no checkout pelo Windows.

```sh
export RABBITMQ_HOME=/caminho/absoluto/rabbitmq_server-3.12.1
export KAFKA_HOME=/caminho/absoluto/kafka_2.13-4.2.2
(
  set -eu
  dir=$(mktemp -d)
  trap 'rm -f "$dir/webhook.test" && rmdir "$dir"' EXIT
  go test -mod=readonly -c -o "$dir/webhook.test" ./internal/webhook
  unshare -Urnmpf --mount-proc bash scripts/prova_destinos.sh "$dir/webhook.test"
)
```

O primeiro processo precisa registrar uma falha e uma pendência em cada
destino. O segundo reabre o mesmo banco e confirma uma nova tentativa por
destino, zero pendências e um evento idêntico em cada consumidor.
O script gera certificado e senha descartáveis. Ao sair, o namespace
encerra os processos e o volume em memória é desmontado.

### Fila de teste na AWS

O ensaio local usa HTTPS em loopback e credenciais fictícias.

```sh
go test -mod=readonly -count=1 -v -run '^TestLocalSQSRecovery$' ./internal/webhook
```

O comando seguinte faz chamadas reais e pode gerar cobrança. Use uma conta
de teste em região comercial, com `ZYLPHER_TEST_SQS_ACCOUNT_ID` de 12
dígitos, `ZYLPHER_SQS_REGION` e as credenciais SQS da tabela acima.
Prefira credenciais temporárias com token. Restrinja `sqs:CreateQueue`,
`sqs:SendMessage`, `sqs:ReceiveMessage`, `sqs:DeleteMessage` e
`sqs:DeleteQueue` às filas `zylpher-test-*.fifo` dessa conta e região.
O ensaio ignora `ZYLPHER_SQS_QUEUE_URL` e gera um nome aleatório.

```sh
go test -mod=readonly -count=1 -v -run '^TestLiveAWSSQS$' ./internal/webhook -args -zylpher-live-sqs
```

A primeira tentativa ocorre antes de criar a fila. O teste exige uma
pendência no SQLite. Ele cria a FIFO, reabre o banco e exige uma nova
tentativa, zero pendências e o mesmo JSON recebido. Ao final, confirma a
mensagem e solicita a exclusão da fila temporária. Se ocorrer interrupção,
confira na conta de teste se restou uma fila desta execução.
Registre apenas data, região, resultado e contagem. `SKIP` mantém a
validação em aberto.
