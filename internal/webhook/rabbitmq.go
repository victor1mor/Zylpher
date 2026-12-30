package webhook

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func (d *Dispatcher) openRabbitMQ(ctx context.Context, cfg map[string]string, secure *tls.Config) (*Dispatcher, error) {
	u, err := url.Parse(cfg["URL"])
	if err != nil || u.Scheme != "amqps" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("RabbitMQ requires an amqps URL without credentials, query or fragment")
	}
	port := u.Port()
	if port == "" {
		port = "5671"
	}
	addr := net.JoinHostPort(u.Hostname(), port)
	vhost := strings.TrimPrefix(u.Path, "/")
	if vhost == "" {
		vhost = "/"
	}
	queue := cfg["QUEUE"]
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 || len(queue) > 255 || len(vhost) > 255 || strings.ContainsRune(vhost, 0) {
		return nil, errors.New("invalid RabbitMQ port, virtual host or queue")
	}
	key := "rabbitmq\x00" + addr + "\x00" + vhost + "\x00" + queue
	auth := &amqp.PlainAuth{Username: cfg["USERNAME"], Password: cfg["PASSWORD"]}
	return d.openPersistentDispatcher(ctx, key, func(ctx context.Context, body []byte) error {
		// ponytail: one connection per attempt. Reuse a channel with per-publish
		// correlation if throughput requires it. Closing the socket interrupts AMQP RPCs.
		dialer := tls.Dialer{Config: secure}
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return errors.New("RabbitMQ TLS connection failed")
		}
		defer conn.Close()
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		broker, err := amqp.Open(conn, amqp.Config{
			Vhost: vhost, Locale: "en_US", Heartbeat: 10 * time.Second, SASL: []amqp.Authentication{auth},
		})
		if err != nil {
			return errors.New("RabbitMQ handshake failed")
		}
		channel, err := broker.Channel()
		if err != nil || channel.Confirm(false) != nil {
			return errors.New("RabbitMQ publisher confirms unavailable")
		}
		returns := channel.NotifyReturn(make(chan amqp.Return, 1))
		receipt, err := channel.PublishWithDeferredConfirmWithContext(ctx, "", queue, true, false, amqp.Publishing{
			DeliveryMode: amqp.Persistent, ContentType: "application/json", Body: body,
		})
		if err != nil || receipt == nil {
			return errors.New("RabbitMQ publish failed")
		}
		if ok, err := receipt.WaitContext(ctx); err != nil || !ok {
			return errors.New("RabbitMQ did not confirm publication")
		}
		// RabbitMQ returns an unroutable mandatory publication before confirming it.
		select {
		case _, ok := <-returns:
			if ok {
				return errors.New("RabbitMQ returned the publication")
			}
		default:
		}
		return nil
	})
}
