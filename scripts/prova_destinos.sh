#!/usr/bin/env bash
# Linux. Launch with unshare -Urnmpf --mount-proc, as shown in docs/destinos.md.
set -euo pipefail
umask 077
if [[ $$ != 1 || $EUID != 0 || $(ip -o link show | wc -l) != 1 || ! -d /sys/class/net/lo ]]; then
  echo 'Use unshare -Urnmpf --mount-proc with only loopback' >&2
  exit 1
fi
: "${KAFKA_HOME:?Set KAFKA_HOME to an absolute Kafka directory}"
: "${RABBITMQ_HOME:?Set RABBITMQ_HOME to the RabbitMQ distribution with sbin/rabbitmq-server}"
test -x "$RABBITMQ_HOME/sbin/rabbitmq-server"
test -x "$KAFKA_HOME/bin/kafka-server-start.sh"
bin=$(realpath "${1:?Specify the webhook test binary}")
test -x "$bin"
"$bin" -test.list '^TestPrivateBrokers$' | grep -qx TestPrivateBrokers
ip link set lo up
lab=$(mktemp -d)
mount -t tmpfs -o size=512m,mode=700 tmpfs "$lab"
cleanup() {
  cd /
  umount -l "$lab"
  rmdir "$lab"
}
trap cleanup EXIT
cd "$lab"
export HOME="$lab" TMPDIR="$lab" ZYLPHER_TEST_BROKER_DIR="$lab"
secret=$(openssl rand -hex 24)
export ZYLPHER_TEST_BROKER_PASSWORD="$secret"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=localhost \
  -addext 'subjectAltName=IP:127.0.0.1' -keyout key.pem -out cert.pem 2>cert.log
openssl pkcs12 -export -in cert.pem -inkey key.pem -out broker.p12 -passout env:ZYLPHER_TEST_BROKER_PASSWORD

run_stage() {
  ZYLPHER_TEST_BROKERS="$1" "$bin" -test.run '^TestPrivateBrokers$' -test.v -test.timeout=50s
}
run_stage down

export RABBITMQ_CONFIG_FILE="$lab/rabbitmq.conf" RABBITMQ_CONF_ENV_FILE="$lab/empty-env"
export RABBITMQ_NODENAME=probe@localhost RABBITMQ_MNESIA_BASE="$lab/mnesia" RABBITMQ_LOG_BASE="$lab/log"
export RABBITMQ_ENABLED_PLUGINS_FILE="$lab/enabled_plugins" RABBITMQ_PID_FILE="$lab/rabbit.pid"
export ERL_EPMD_ADDRESS=127.0.0.1 ERL_FLAGS='+S 2:2'
epmd -daemon
cat > rabbitmq.conf <<EOF
listeners.tcp = none
listeners.ssl.1 = 127.0.0.1:15671
ssl_options.cacertfile = $lab/cert.pem
ssl_options.certfile = $lab/cert.pem
ssl_options.keyfile = $lab/key.pem
ssl_options.verify = verify_none
ssl_options.fail_if_no_peer_cert = false
default_user = probe
default_pass = $secret
disk_free_limit.absolute = 16MB
EOF
"$RABBITMQ_HOME/sbin/rabbitmq-server" >rabbit.log 2>&1 &
rabbit=$!

export LOG_DIR="$lab/kafka-logs" KAFKA_HEAP_OPTS="-Xms128m -Xmx384m"
cat > server.properties <<EOF
process.roles=broker,controller
node.id=1
controller.quorum.voters=1@127.0.0.1:19093
controller.listener.names=CONTROLLER
listener.security.protocol.map=INTERNAL:PLAINTEXT,CONTROLLER:PLAINTEXT,CLIENT:SASL_SSL
listeners=INTERNAL://127.0.0.1:19092,CONTROLLER://127.0.0.1:19093,CLIENT://127.0.0.1:19094
advertised.listeners=INTERNAL://127.0.0.1:19092,CLIENT://127.0.0.1:19094
inter.broker.listener.name=INTERNAL
log.dirs=$lab/records
log.segment.bytes=1048576
num.partitions=1
offsets.topic.replication.factor=1
transaction.state.log.replication.factor=1
transaction.state.log.min.isr=1
sasl.enabled.mechanisms=SCRAM-SHA-512
listener.name.client.scram-sha-512.sasl.jaas.config=org.apache.kafka.common.security.scram.ScramLoginModule required;
ssl.keystore.type=PKCS12
ssl.keystore.location=$lab/broker.p12
ssl.keystore.password=$secret
ssl.key.password=$secret
EOF
"$KAFKA_HOME/bin/kafka-storage.sh" format -t "$("$KAFKA_HOME/bin/kafka-storage.sh" random-uuid)" \
  -c server.properties --add-scram "SCRAM-SHA-512=[name=probe,password=$secret]" >format.log 2>&1
"$KAFKA_HOME/bin/kafka-server-start.sh" server.properties >kafka.log 2>&1 &
kafka=$!
for i in {1..90}; do
  if ! kill -0 "$rabbit" 2>/dev/null || ! kill -0 "$kafka" 2>/dev/null; then
    echo 'A private broker exited before becoming ready.' >&2
    exit 1
  fi
  if (exec 3<>/dev/tcp/127.0.0.1/15671 && exec 4<>/dev/tcp/127.0.0.1/19094) 2>/dev/null; then
    break
  fi
  if [[ $i == 90 ]]; then echo 'Private brokers not ready' >&2; exit 1; fi
  sleep 1
done
"$KAFKA_HOME/bin/kafka-topics.sh" --bootstrap-server 127.0.0.1:19092 \
  --create --topic events --partitions 1 --replication-factor 1
run_stage up
