package webhook

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/sasl/scram"
)

func (d *Dispatcher) openKafka(ctx context.Context, cfg map[string]string, secure *tls.Config) (*Dispatcher, error) {
	topic := cfg["TOPIC"]
	if topic == "." || topic == ".." || !regexp.MustCompile(`^[a-zA-Z0-9._-]{1,249}$`).MatchString(topic) {
		return nil, errors.New("invalid Kafka topic")
	}
	brokers := strings.Split(cfg["BROKERS"], ",")
	for i, broker := range brokers {
		brokers[i] = strings.TrimSpace(broker)
		host, port, err := net.SplitHostPort(brokers[i])
		n, parseErr := strconv.ParseUint(port, 10, 16)
		if err != nil || host == "" || strings.ContainsAny(host, " /@?#") || parseErr != nil || n == 0 {
			return nil, errors.New("Kafka brokers require host:port entries")
		}
	}
	slices.Sort(brokers)
	brokers = slices.Compact(brokers)
	auth := scram.Auth{User: cfg["USERNAME"], Pass: cfg["PASSWORD"]}
	client, err := kgo.NewClient(
		kgo.SeedBrokers(brokers...), kgo.DialTLSConfig(secure), kgo.SASL(auth.AsSha512Mechanism()),
		kgo.RequiredAcks(kgo.AllISRAcks()), kgo.AllowIdempotentProduceCancellation(),
		kgo.DialTimeout(2*time.Second), kgo.ProduceRequestTimeout(2*time.Second),
		kgo.RequestTimeoutOverhead(time.Second), kgo.RecordDeliveryTimeout(4*time.Second),
	)
	if err != nil {
		return nil, errors.New("invalid Kafka producer configuration")
	}
	key := "kafka\x00" + strings.Join(brokers, ",") + "\x00" + topic
	target, err := d.openPersistentDispatcher(ctx, key, func(ctx context.Context, body []byte) error {
		record := &kgo.Record{Topic: topic, Value: body}
		if client.ProduceSync(ctx, record).FirstErr() != nil {
			return errors.New("Kafka did not confirm publication")
		}
		return nil
	})
	if err != nil {
		client.Close()
		return nil, err
	}
	target.outbox.closeTransport = sync.OnceFunc(client.Close)
	return target, nil
}
