package webhook

import (
	"context"
	"crypto/md5"
	"crypto/rand"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/victor1mor/Zylpher/internal/domain"
)

var liveSQS = flag.Bool("zylpher-live-sqs", false, "create and delete a temporary AWS SQS FIFO queue")

func TestLiveAWSSQS(t *testing.T) {
	if !*liveSQS {
		t.Skip("see docs/destinos.md for explicit AWS opt-in")
	}
	env := make(map[string]string)
	for _, key := range []string{"REGION", "ACCESS_KEY_ID", "SECRET_ACCESS_KEY", "SESSION_TOKEN"} {
		env["ZYLPHER_SQS_"+key] = os.Getenv("ZYLPHER_SQS_" + key)
	}
	region, account := env["ZYLPHER_SQS_REGION"], os.Getenv("ZYLPHER_TEST_SQS_ACCOUNT_ID")
	if !regexp.MustCompile("^[a-z0-9-]+$").MatchString(region) || !regexp.MustCompile("^[0-9]{12}$").MatchString(account) {
		t.Fatal("expected a commercial AWS region and test account ID")
	}
	checkSQSRecovery(t, env, "https://sqs."+region+".amazonaws.com", account, destinationHTTPClient(nil))
}

func checkSQSRecovery(t *testing.T, env map[string]string, endpoint, account string, httpClient *http.Client) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	defer httpClient.CloseIdleConnections()
	name := "zylpher-test-" + rand.Text() + ".fifo"
	queue := endpoint + "/" + account + "/" + name
	env["ZYLPHER_SQS_QUEUE_URL"] = queue
	path := filepath.Join(t.TempDir(), "outbox.db")
	open := func() *Dispatcher {
		t.Helper()
		d := NewInactiveDispatcher(path)
		if err := ConfigureDestinations(ctx, d, func(k string) string { return env[k] }); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := open()
	defer func() { d.Close() }()
	event := domain.WebhookEvent{ID: "missing-queue", Event: "message.received", Session: "probe", Payload: "synthetic"}
	if err := d.Dispatch(ctx, event); err != nil {
		t.Fatal(err)
	}
	if _, err := d.targets["sqs"].deliverNext(ctx, slog.Default()); err != nil {
		t.Fatal(err)
	}
	if m, err := d.targets["sqs"].Metrics(ctx); err != nil || m.Pending != 1 || m.DeliveryFailures != 1 {
		t.Fatalf("expected one durable pending event: %+v, %v", m, err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}

	client := sqs.New(sqs.Options{Region: env["ZYLPHER_SQS_REGION"], BaseEndpoint: &endpoint, HTTPClient: httpClient,
		RetryMaxAttempts: 1, Credentials: credentials.NewStaticCredentialsProvider(
			env["ZYLPHER_SQS_ACCESS_KEY_ID"], env["ZYLPHER_SQS_SECRET_ACCESS_KEY"], env["ZYLPHER_SQS_SESSION_TOKEN"])})
	created, err := client.CreateQueue(ctx, &sqs.CreateQueueInput{QueueName: &name, Attributes: map[string]string{"FifoQueue": "true"}})
	// Clean up our random name even if the operator specified the wrong test account.
	if err != nil || !regexp.MustCompile("^"+regexp.QuoteMeta(endpoint)+"/[0-9]{12}/"+regexp.QuoteMeta(name)+"$").MatchString(aws.ToString(created.QueueUrl)) {
		t.Fatalf("creation or URL check failed, check temporary queue %s", name)
	}
	defer func() {
		cleanup, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := client.DeleteQueue(cleanup, &sqs.DeleteQueueInput{QueueUrl: created.QueueUrl}); err != nil {
			t.Errorf("failed to remove temporary queue %s", name)
		}
	}()
	if *created.QueueUrl != queue {
		t.Fatal("SQS credentials do not match the configured test account")
	}
	// SQS requires a second after creation. The outbox also waits one second.
	time.Sleep(time.Second)
	d = open()
	if m, err := d.targets["sqs"].Metrics(ctx); err != nil || m.Pending != 1 {
		t.Fatalf("expected one event after restart: %+v, %v", m, err)
	}
	if _, err := d.targets["sqs"].deliverNext(ctx, slog.Default()); err != nil {
		t.Fatal(err)
	}
	if m, err := d.targets["sqs"].Metrics(ctx); err != nil || m != (QueueMetrics{Retries: 1}) {
		t.Fatalf("after recovery: %+v, %v", m, err)
	}
	got, err := client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{QueueUrl: &queue, WaitTimeSeconds: 10, MaxNumberOfMessages: 10})
	body, marshalErr := json.Marshal(event)
	if err != nil || marshalErr != nil || len(got.Messages) != 1 || aws.ToString(got.Messages[0].Body) != string(body) {
		t.Fatal("expected a single matching event in the temporary queue")
	}
	if _, err := client.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: &queue, ReceiptHandle: got.Messages[0].ReceiptHandle}); err != nil {
		t.Fatal("could not acknowledge the test event")
	}
	t.Log("SQS: matching event received after reopening SQLite, retries=1 pending=0")
}

func TestLocalSQSRecovery(t *testing.T) {
	var mu sync.Mutex
	var body string
	steps := []string{"SendMessage", "CreateQueue", "SendMessage", "ReceiveMessage", "DeleteMessage", "DeleteQueue"}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var msg struct{ QueueName, MessageBody string }
		if len(steps) == 0 || r.Header.Get("X-Amz-Target") != "AmazonSQS."+steps[0] || json.NewDecoder(r.Body).Decode(&msg) != nil {
			t.Error("unexpected SQS request")
			http.Error(w, "", 400)
			return
		}
		steps = steps[1:]
		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		switch r.Header.Get("X-Amz-Target") {
		case "AmazonSQS.SendMessage":
			if body == "" {
				body = msg.MessageBody
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"__type":"QueueDoesNotExist"}`)
				return
			}
			if msg.MessageBody != body {
				t.Error("event changed on retry")
			}
			fmt.Fprintf(w, `{"MessageId":"accepted","MD5OfMessageBody":"%x"}`, md5.Sum([]byte(body)))
		case "AmazonSQS.CreateQueue":
			fmt.Fprintf(w, `{"QueueUrl":"https://%s/000000000000/%s"}`, r.Host, msg.QueueName)
		case "AmazonSQS.ReceiveMessage":
			fmt.Fprintf(w, `{"Messages":[{"ReceiptHandle":"test","Body":%q,"MD5OfBody":"%x"}]}`, body, md5.Sum([]byte(body)))
		default:
			fmt.Fprint(w, "{}")
		}
	}))
	defer server.Close()
	env := map[string]string{"ZYLPHER_DESTINATIONS_CA_FILE": testDestinationCA(t, server), "ZYLPHER_SQS_REGION": "us-east-1",
		"ZYLPHER_SQS_ACCESS_KEY_ID": "test", "ZYLPHER_SQS_SECRET_ACCESS_KEY": "test"}
	checkSQSRecovery(t, env, server.URL, "000000000000", server.Client())
	mu.Lock()
	defer mu.Unlock()
	if len(steps) != 0 {
		t.Fatalf("missing calls: %v", steps)
	}
}
