package media

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"flag"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/victor1mor/Zylpher/internal/domain"
)

// Opt-in integration. Only a binary path is accepted, never an existing server.
func TestPrivateMinIO(t *testing.T) {
	binary := os.Getenv("ZYLPHER_TEST_MINIO_BIN")
	if binary == "" {
		t.Skip("set ZYLPHER_TEST_MINIO_BIN to an absolute path to test a private MinIO process")
	}
	if !filepath.IsAbs(binary) {
		t.Fatal("expected an absolute MinIO executable path")
	}
	dir := t.TempDir()
	certs := filepath.Join(dir, "certs")
	if err := os.Mkdir(certs, 0o700); err != nil {
		t.Fatal(err)
	}
	// Reuse the Go test certificate and its matching loopback-only client.
	tls := httptest.NewTLSServer(nil)
	client := tls.Client()
	cert := tls.TLS.Certificates[0]
	addr := tls.Listener.Addr().String()
	tls.Close()
	host, _, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("expected loopback")
	}
	key, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{
		"public.crt":  {Type: "CERTIFICATE", Bytes: cert.Certificate[0]},
		"private.key": {Type: "PRIVATE KEY", Bytes: key},
	} {
		if err := os.WriteFile(filepath.Join(certs, name), pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	user, password := rand.Text()[:16], rand.Text()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "server", "--address", addr, "--certs-dir", certs, filepath.Join(dir, "data"))
	cmd.Dir = dir
	cmd.Env = []string{"MINIO_ROOT_USER=" + user, "MINIO_ROOT_PASSWORD=" + password, "MINIO_BROWSER=off", "MINIO_UPDATE=off", "HOME=" + dir, "TMPDIR=" + dir}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	endpoint := "https://" + addr
	client.Timeout = 2 * time.Second
	for {
		res, err := client.Get(endpoint + "/minio/health/cluster")
		if err == nil {
			res.Body.Close()
			if res.StatusCode == 200 {
				break
			}
		}
		select {
		case <-ctx.Done():
			t.Fatal("private MinIO did not become ready")
		case <-time.After(100 * time.Millisecond):
		}
	}
	const bucket = "zylpher-test"
	creator := s3.New(s3.Options{Region: "us-east-1", BaseEndpoint: &endpoint, UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(user, password, ""), HTTPClient: client})
	if _, err := creator.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(bucket)}); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"ZYLPHER_MEDIA_BACKEND": "minio", "ZYLPHER_S3_ENDPOINT": endpoint, "ZYLPHER_S3_REGION": "us-east-1",
		"ZYLPHER_S3_BUCKET": bucket, "ZYLPHER_S3_ACCESS_KEY_ID": user, "ZYLPHER_S3_SECRET_ACCESS_KEY": password}
	checkRemoteMedia(t, env, client.Transport)
	checkEmptyBucket(t, ctx, creator, bucket)
}

var liveS3 = flag.Bool("zylpher-live-s3", false, "use a dedicated empty AWS S3 test bucket")

func TestLiveAWSS3(t *testing.T) {
	if !*liveS3 {
		t.Skip("see docs/armazenamento.md for explicit AWS opt-in")
	}
	env := map[string]string{"ZYLPHER_MEDIA_BACKEND": "s3"}
	for _, key := range []string{"REGION", "ACCESS_KEY_ID", "SECRET_ACCESS_KEY", "SESSION_TOKEN"} {
		env["ZYLPHER_S3_"+key] = os.Getenv("ZYLPHER_S3_" + key)
	}
	bucket := os.Getenv("ZYLPHER_TEST_S3_BUCKET")
	env["ZYLPHER_S3_BUCKET"] = bucket
	region := env["ZYLPHER_S3_REGION"]
	if !regexp.MustCompile("^zylpher-test-[a-z0-9-]{0,49}[a-z0-9]$").MatchString(bucket) ||
		!regexp.MustCompile("^[a-z0-9-]+$").MatchString(region) || os.Getenv("ZYLPHER_S3_ENDPOINT") != "" ||
		env["ZYLPHER_S3_ACCESS_KEY_ID"] == "" || env["ZYLPHER_S3_SECRET_ACCESS_KEY"] == "" {
		t.Fatal("expected a dedicated zylpher-test-* bucket, AWS region, credentials and no custom endpoint")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	client := s3.New(s3.Options{Region: region, RetryMaxAttempts: 1, Credentials: credentials.NewStaticCredentialsProvider(
		env["ZYLPHER_S3_ACCESS_KEY_ID"], env["ZYLPHER_S3_SECRET_ACCESS_KEY"], env["ZYLPHER_S3_SESSION_TOKEN"])})
	v, err := client.GetBucketVersioning(ctx, &s3.GetBucketVersioningInput{Bucket: &bucket})
	if err != nil || v.Status != "" {
		t.Fatal("cannot verify that the test bucket has never been versioned")
	}
	checkEmptyBucket(t, ctx, client, bucket)
	checkRemoteMedia(t, env, nil)
	checkEmptyBucket(t, ctx, client, bucket)
	t.Log("S3: uploaded, reopened, checked SHA-256, expired one object and verified empty bucket")
}

func checkEmptyBucket(t *testing.T, ctx context.Context, client *s3.Client, bucket string) {
	t.Helper()
	list, err := client.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: &bucket, MaxKeys: aws.Int32(1)})
	if err != nil || len(list.Contents) != 0 || aws.ToBool(list.IsTruncated) {
		t.Fatal("cannot verify an empty test bucket")
	}
}

func checkRemoteMedia(t *testing.T, env map[string]string, transport http.RoundTripper) {
	t.Helper()
	dir := t.TempDir()
	open := func() *Store {
		t.Helper()
		store, err := NewConfiguredStore(dir, 1024, func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		store.remote.Transport = transport
		return store
	}
	store := open()
	session := "probe-" + rand.Text()
	defer func() {
		if t.Failed() {
			if err := store.DeleteSession(session); err != nil {
				t.Errorf("check synthetic prefix %s/ after cleanup failure", session)
			}
		}
		store.Close()
	}()
	info := domain.ReceivedMedia{ID: "test", Kind: domain.MediaDocument}
	const payload = "isolated media"
	if _, err := store.Save(session, info, []byte(payload)); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	item, data, err := store.Open(session, info.ID)
	if err != nil || string(data) != payload || item.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(payload))) {
		t.Fatalf("download after restart: %v", err)
	}
	if n, err := store.Sweep(time.Minute, time.Now().Add(time.Hour)); err != nil || n != 1 {
		t.Fatalf("expiry: %d, %v", n, err)
	}
}
