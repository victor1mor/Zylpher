package webhook

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

func (d *Dispatcher) openSQS(ctx context.Context, cfg map[string]string, secure *tls.Config) (*Dispatcher, error) {
	queue, region := cfg["QUEUE_URL"], cfg["REGION"]
	u, err := url.Parse(queue)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		len(u.Path) > len("/000000000000/")+80 || !regexp.MustCompile(`^/[0-9]{12}/[A-Za-z0-9_-]+(\.fifo)?$`).MatchString(u.EscapedPath()) ||
		!regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(region) {
		return nil, errors.New("invalid SQS HTTPS queue URL or region")
	}
	httpClient := destinationHTTPClient(secure)
	client := sqs.New(sqs.Options{
		Region: region, BaseEndpoint: aws.String("https://" + u.Host), HTTPClient: httpClient, RetryMaxAttempts: 1,
		Credentials: credentials.NewStaticCredentialsProvider(cfg["ACCESS_KEY_ID"], cfg["SECRET_ACCESS_KEY"], cfg["SESSION_TOKEN"]),
	})
	target, err := d.openPersistentDispatcher(ctx, "sqs\x00"+region+"\x00"+queue, func(ctx context.Context, body []byte) error {
		input := &sqs.SendMessageInput{QueueUrl: &queue, MessageBody: aws.String(string(body))}
		if strings.HasSuffix(queue, ".fifo") {
			input.MessageGroupId = aws.String("zylpher")
			input.MessageDeduplicationId = aws.String(fmt.Sprintf("%x", sha256.Sum256(body)))
		}
		output, err := client.SendMessage(ctx, input)
		if err != nil || output == nil || aws.ToString(output.MessageId) == "" || aws.ToString(output.MD5OfMessageBody) == "" {
			return errors.New("SQS did not confirm publication")
		}
		return nil
	})
	if err == nil {
		target.outbox.closeTransport = httpClient.CloseIdleConnections
	}
	return target, err
}
