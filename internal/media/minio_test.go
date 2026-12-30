package media

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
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
	open := func() *Store {
		t.Helper()
		store, err := NewConfiguredStore(filepath.Join(dir, "catalog"), 1024, func(k string) string { return env[k] })
		if err != nil {
			t.Fatal(err)
		}
		store.remote.Transport = client.Transport
		return store
	}
	store := open()
	info := domain.ReceivedMedia{ID: "test", Kind: domain.MediaDocument}
	if _, err := store.Save("private", info, []byte("isolated media")); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = open()
	defer store.Close()
	if _, data, err := store.Open("private", info.ID); err != nil || string(data) != "isolated media" {
		t.Fatalf("download after restart: %v", err)
	}
	if n, err := store.Sweep(time.Minute, time.Now().Add(time.Hour)); err != nil || n != 1 {
		t.Fatalf("expiry: %d, %v", n, err)
	}
	list, err := creator.ListObjectsV2(ctx, &s3.ListObjectsV2Input{Bucket: aws.String(bucket)})
	if err != nil || len(list.Contents) != 0 {
		t.Fatalf("bucket not empty after expiry: %v", err)
	}
}
