package media

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/victor1mor/Zylpher/internal/domain"
	_ "modernc.org/sqlite"
)

type objectStore struct {
	PresignedStore
	ctx      context.Context
	cancel   context.CancelFunc
	mu       sync.Mutex
	sessions map[string]*sessionLock
}

type sessionLock struct {
	sync.Mutex
	users int
}

// Serialize catalog and network changes per session, never across sessions.
func (r *objectStore) lock(session string) func() {
	r.mu.Lock()
	l := r.sessions[session]
	if l == nil {
		l = &sessionLock{}
		r.sessions[session] = l
	}
	l.users++
	r.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		r.mu.Lock()
		l.users--
		if l.users == 0 {
			delete(r.sessions, session)
		}
		r.mu.Unlock()
	}
}

// NewConfiguredStore never discovers credentials or endpoints from the host.
func NewConfiguredStore(dir string, maxBytes int64, getenv func(string) string) (*Store, error) {
	store := NewStore(dir, maxBytes)
	backend := getenv("ZYLPHER_MEDIA_BACKEND")
	if backend == "" || backend == "disk" {
		if err := checkRemoteCatalog(dir); err != nil {
			return nil, err
		}
		return store, nil
	}
	if backend != "s3" && backend != "minio" {
		return nil, errors.New("invalid ZYLPHER_MEDIA_BACKEND")
	}
	bucket, region := getenv("ZYLPHER_S3_BUCKET"), getenv("ZYLPHER_S3_REGION")
	endpoint := getenv("ZYLPHER_S3_ENDPOINT")
	access, secret := getenv("ZYLPHER_S3_ACCESS_KEY_ID"), getenv("ZYLPHER_S3_SECRET_ACCESS_KEY")
	if strings.TrimSpace(dir) == "" || maxBytes <= 0 ||
		!regexp.MustCompile("^[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]$").MatchString(bucket) || strings.Contains(bucket, "..") ||
		!regexp.MustCompile("^[a-z0-9-]+$").MatchString(region) || strings.TrimSpace(access) == "" || strings.TrimSpace(secret) == "" {
		return nil, errors.New("check S3 bucket, region, credentials and media directory")
	}
	opts := s3.Options{
		Region:                     region,
		Credentials:                credentials.NewStaticCredentialsProvider(access, secret, getenv("ZYLPHER_S3_SESSION_TOKEN")),
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}
	if endpoint != "" || backend == "minio" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
			u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Path != "" && u.Path != "/" {
			return nil, errors.New("ZYLPHER_S3_ENDPOINT must be an HTTPS origin")
		}
		endpoint = "https://" + u.Host
		opts.BaseEndpoint = aws.String(endpoint)
		opts.UsePathStyle = true
	}
	if err := checkLocalAttachments(dir); err != nil {
		return nil, err
	}
	client := s3.NewPresignClient(s3.New(opts), func(o *s3.PresignOptions) { o.Expires = 2 * time.Minute })
	r := &objectStore{sessions: make(map[string]*sessionLock)}
	r.URL = func(ctx context.Context, method, key string) (string, error) {
		var signed *v4.PresignedHTTPRequest
		var err error
		switch method {
		case http.MethodPut:
			signed, err = client.PresignPutObject(ctx, &s3.PutObjectInput{Bucket: &bucket, Key: &key})
		case http.MethodGet:
			signed, err = client.PresignGetObject(ctx, &s3.GetObjectInput{Bucket: &bucket, Key: &key})
		case http.MethodDelete:
			signed, err = client.PresignDeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &bucket, Key: &key})
		default:
			return "", domain.ErrInvalidInput
		}
		if err != nil {
			return "", domain.ErrRemoteFailure
		}
		return signed.URL, nil
	}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	if err := r.initCatalog(dir, strings.Join([]string{backend, endpoint, region, bucket}, "\n")); err != nil {
		r.cancel()
		return nil, err
	}
	store.remote = r
	return store, nil
}

// A backend switch must not strand attachments that the new session cleanup cannot reach.
func checkLocalAttachments(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("cannot verify media directory containing symlinks")
		}
		if !entry.IsDir() {
			continue
		}
		f, err := os.Open(filepath.Join(dir, entry.Name()))
		if err != nil {
			return err
		}
		_, err = f.Readdirnames(1)
		f.Close()
		if errors.Is(err, io.EOF) {
			continue
		}
		if err != nil {
			return err
		}
		return errors.New("cannot switch media backend while disk attachments remain")
	}
	return nil
}

func checkRemoteCatalog(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	path, err := filepath.Abs(filepath.Join(dir, "objects.sqlite"))
	if err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("invalid remote media catalog")
	}
	db, err := openMediaCatalog(path, url.Values{"mode": {"ro"}})
	if err != nil {
		return err
	}
	defer db.Close()
	var pending bool
	if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM media_objects)").Scan(&pending); err != nil {
		return err
	}
	if pending {
		return errors.New("cannot switch to disk while the remote media catalog contains attachments")
	}
	return nil
}

func openMediaCatalog(path string, query url.Values) (*sql.DB, error) {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return sql.Open("sqlite", (&url.URL{Scheme: "file", Path: path, RawQuery: query.Encode()}).String())
}

func (r *objectStore) initCatalog(dir, target string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return err
	}
	path, err := filepath.Abs(filepath.Join(dir, "objects.sqlite"))
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(file.Chmod(0o600), file.Close()); err != nil {
		return err
	}
	query := url.Values{"_pragma": {"busy_timeout(2000)", "synchronous(FULL)"}}
	db, err := openMediaCatalog(path, query)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	if err := r.UseCatalog(r.ctx, db); err != nil {
		db.Close()
		return err
	}
	// Never read or delete an old catalog's keys in a different bucket.
	_, err = db.ExecContext(r.ctx, "CREATE TABLE IF NOT EXISTS media_target (id INTEGER PRIMARY KEY, target TEXT NOT NULL)")
	if err == nil {
		_, err = db.ExecContext(r.ctx, "INSERT OR IGNORE INTO media_target VALUES (1, ?)", target)
	}
	var saved string
	if err == nil {
		err = db.QueryRowContext(r.ctx, "SELECT target FROM media_target WHERE id = 1").Scan(&saved)
	}
	if err == nil && saved != target {
		err = errors.New("media catalog belongs to a different S3 target")
	}
	if err != nil {
		db.Close()
	}
	return err
}

// Cancel interrupts remote work during shutdown. Close the catalog after workers stop.
func (s *Store) Cancel() {
	if s.remote != nil {
		s.remote.cancel()
	}
}

func (s *Store) Close() error {
	if s.remote == nil {
		return nil
	}
	s.Cancel()
	return s.remote.catalog.Close()
}

func (r *objectStore) open(session, id string) (Item, []byte, error) {
	items, err := r.Versions(r.ctx, session, id)
	if err == nil && len(items) == 0 {
		// A process may have stopped after a PUT but before confirming its metadata.
		err = r.Reconcile(r.ctx, session, id)
		if err == nil {
			items, err = r.Versions(r.ctx, session, id)
		}
	}
	if err != nil {
		return Item{}, nil, err
	}
	if len(items) == 0 {
		return Item{}, nil, domain.ErrNotFound
	}
	data, err := r.Get(r.ctx, session, items[0])
	if err != nil {
		return Item{}, nil, err
	}
	return items[0], data, nil
}

// A zero cutoff is an explicit deletion. Delete older versions first, so a
// partial failure does not expose an older copy after removing the latest.
func (r *objectStore) remove(session, id string, cutoff time.Time) (int, error) {
	count := 0
	reconcile := false
	for _, confirmed := range []bool{false, true} {
		items, err := r.versions(r.ctx, session, id, confirmed)
		if err != nil {
			return count, err
		}
		for i := len(items) - 1; i >= 0; i-- {
			if err := r.ctx.Err(); err != nil {
				return count, err
			}
			if !cutoff.IsZero() && items[i].StoredAt.After(cutoff) {
				reconcile = reconcile || !confirmed
				continue
			}
			if _, err := r.request(r.ctx, http.MethodDelete, session, items[i], nil); err != nil {
				return count, err
			}
			count++
		}
	}
	if reconcile {
		return count, r.Reconcile(r.ctx, session, id)
	}
	return count, nil
}

// DeleteSession holds the session lock. Sweep takes it per attachment after
// closing the query, then rechecks each version against the cutoff.
func (r *objectStore) cleanup(session string, cutoff time.Time) (int, error) {
	query, arg := "session = ?", any(session)
	if session == "" {
		query, arg = "stored_at <= ? OR confirmed = 0", cutoff.UnixNano()
	}
	rows, err := r.catalog.QueryContext(r.ctx, "SELECT DISTINCT session, id FROM media_objects WHERE "+query, arg)
	if err != nil {
		return 0, err
	}
	var pairs [][2]string
	for rows.Next() {
		var pair [2]string
		if err := rows.Scan(&pair[0], &pair[1]); err != nil {
			rows.Close()
			return 0, err
		}
		pairs = append(pairs, pair)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	count := 0
	var failures []error
	for _, p := range pairs {
		if r.ctx.Err() != nil {
			return count, r.ctx.Err()
		}
		var unlock func()
		if session == "" {
			unlock = r.lock(p[0])
		}
		n, err := r.remove(p[0], p[1], cutoff)
		if unlock != nil {
			unlock()
		}
		count += n
		if stop := r.ctx.Err(); stop != nil {
			return count, stop
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return count, errors.Join(failures...)
}
