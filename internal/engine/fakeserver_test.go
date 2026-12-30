package engine

import (
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/coder/websocket"
	"go.mau.fi/libsignal/ecc"
	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waAdv"
	"go.mau.fi/whatsmeow/proto/waCert"
	waE2E "go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"go.mau.fi/whatsmeow/socket"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"go.mau.fi/whatsmeow/util/gcmutil"
	"go.mau.fi/whatsmeow/util/keys"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
)

// Tests in this package only accept certificates of the fake server, never of WhatsApp.
var fakeRoot = keys.NewKeyPair()

// Every client clones the default transport, so this keeps the whole package off the real
// network, including a client that a test forgot to route to the fake server.
func init() {
	whatsmeow.WACertPubKey = *fakeRoot.Pub
	transport := http.DefaultTransport.(*http.Transport)
	transport.Proxy = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, _, err := net.SplitHostPort(address)
		if err != nil || (host != "127.0.0.1" && host != "::1") {
			return nil, fmt.Errorf("tests must not reach %s", address)
		}
		return new(net.Dialer).DialContext(ctx, network, address)
	}
}

// fakeServer speaks enough of the WhatsApp protocol on 127.0.0.1 to log in a synthetic device,
// so tests exercise the real whatsmeow connection and its automatic reconnection.
type fakeServer struct {
	addr   string
	static *keys.KeyPair
	cert   []byte
	closed chan struct{}
	stop   func()

	mu    sync.Mutex
	dials int
	// silent holds every dial until its context ends or silent is lifted. refuse fails them
	// right away.
	silent, refuse bool
	// mute opens connections and never answers their login.
	mute   bool
	lifted chan struct{}
	// answers, when set, holds the answer to every question until it is closed.
	answers      chan struct{}
	group        *waBinary.Node
	contactReply func(waBinary.Node) waBinary.Node
	// unanswered messages are received and not acknowledged; received keeps the ID of each one.
	unanswered int
	tokens     int // privacy tokens answered
	received   []string
	// trying and peak count the connection attempts in progress, now and at most.
	trying, peak int
	peers        map[*fakePeer]bool
}

type fakePeer struct {
	conn *websocket.Conn
	send func(waBinary.Node)
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	server := &fakeServer{
		static: keys.NewKeyPair(), closed: make(chan struct{}), lifted: make(chan struct{}),
		peers: make(map[*fakePeer]bool),
	}
	intermediate := keys.NewKeyPair()
	certificate := func(serial, issuer uint32, key, signer *keys.KeyPair) *waCert.CertChain_NoiseCertificate {
		details, err := proto.Marshal(&waCert.CertChain_NoiseCertificate_Details{
			Serial: &serial, IssuerSerial: &issuer, Key: key.Pub[:],
			NotBefore: proto.Uint64(uint64(time.Now().Add(-time.Hour).Unix())),
			NotAfter:  proto.Uint64(uint64(time.Now().Add(time.Hour).Unix())),
		})
		if err != nil {
			t.Fatal(err)
		}
		signature := ecc.CalculateSignature(ecc.NewDjbECPrivateKey(*signer.Priv), details)
		return &waCert.CertChain_NoiseCertificate{Details: details, Signature: signature[:]}
	}
	var err error
	server.cert, err = proto.Marshal(&waCert.CertChain{
		Intermediate: certificate(1, 0, intermediate, fakeRoot),
		Leaf:         certificate(2, 1, server.static, intermediate),
	})
	if err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewServer(http.HandlerFunc(server.serve))
	server.addr = listener.Listener.Addr().String()
	server.stop = sync.OnceFunc(func() {
		close(server.closed)
		server.drop("")
		listener.Close()
	})
	t.Cleanup(server.stop)
	return server
}

// dial replaces the network of a client: whatever the address, it only reaches the fake server.
func (s *fakeServer) dial(ctx context.Context, _, _ string) (net.Conn, error) {
	s.mu.Lock()
	s.dials++
	silent, refuse, lifted := s.silent, s.refuse, s.lifted
	s.mu.Unlock()
	if refuse {
		return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("network is unreachable")}
	}
	if silent {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-s.closed:
			return nil, net.ErrClosed
		case <-lifted:
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("network is unreachable")}
		}
	}
	return new(net.Dialer).DialContext(ctx, "tcp", s.addr)
}

func (s *fakeServer) set(change func(*fakeServer)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

func (s *fakeServer) dialed() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dials
}

// send delivers a node on every connection.
func (s *fakeServer) send(node waBinary.Node) {
	for _, peer := range s.connections() {
		peer.send(node)
	}
}

// drop closes every connection, after a stream error when code is not empty.
func (s *fakeServer) drop(code string) {
	if code != "" {
		s.send(streamError(code))
		time.Sleep(50 * time.Millisecond)
	}
	for _, peer := range s.connections() {
		_ = peer.conn.CloseNow()
	}
}

func (s *fakeServer) connections() []*fakePeer {
	s.mu.Lock()
	defer s.mu.Unlock()
	peers := make([]*fakePeer, 0, len(s.peers))
	for peer := range s.peers {
		peers = append(peers, peer)
	}
	return peers
}

func streamError(code string) waBinary.Node {
	return waBinary.Node{Tag: "stream:error", Attrs: waBinary.Attrs{"code": code}}
}

// newWhatsApp returns a client paired with a synthetic device that can only reach the server.
func (s *fakeServer) newWhatsApp(t *testing.T) *WhatsApp {
	t.Helper()
	w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	s.pair(t, w)
	return w
}

// pair gives the client a synthetic device and routes it to the server.
func (s *fakeServer) pair(t *testing.T, w *WhatsApp) {
	t.Helper()
	device := w.client.Store
	device.ID = &types.JID{User: "10000000000", Device: 1, Server: types.DefaultUserServer}
	device.LID = types.JID{User: "20000000000", Device: 1, Server: types.HiddenUserServer}
	device.Account = &waAdv.ADVSignedDeviceIdentity{
		Details: []byte{1}, AccountSignature: make([]byte, 64),
		AccountSignatureKey: make([]byte, 32), DeviceSignature: make([]byte, 64),
	}
	if err := device.Save(t.Context()); err != nil {
		t.Fatal(err)
	}
	// A client is made again to see the pairing, with the hooks of the production one.
	old := w.client
	w.client = whatsmeow.NewClient(device, nil)
	w.client.AutoReconnectHook, w.client.GetClientPayload = old.AutoReconnectHook, old.GetClientPayload
	w.client.AddEventHandler(w.handleEvent)
	s.route(w)
}

// route sends a client to the server. An unpaired device dials with the pre-login client.
func (s *fakeServer) route(w *WhatsApp) {
	s.mu.Lock()
	group := s.group
	s.mu.Unlock()
	if group != nil {
		w.client.UseRetryMessageStore = true
		w.client.SetMediaHTTPClient(&http.Client{Transport: roundTripper(func(r *http.Request) (*http.Response, error) {
			if r.URL.Host != "media.invalid" || r.Method != http.MethodPost {
				return nil, errors.New("unexpected upload")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"url":"https://media.invalid/test","direct_path":"/test"}`))}, nil
		})})
	}
	client := func(dial func(context.Context, string, string) (net.Conn, error)) *http.Client {
		return &http.Client{Transport: s.count(&http.Transport{DialContext: dial, DialTLSContext: dial})}
	}
	w.client.SetWebsocketHTTPClient(client(s.dial))
	w.client.SetPreLoginHTTPClient(client(s.dialPairing))
}

// dialPairing dials for the pre-login client, the only one that shows QR codes.
//
// whatsmeow sends a QR code and closes that channel on a drop with nothing ordering the two
// (qrchan.go): a real defect, which can panic with "send on closed channel". Remove this once the
// library is fixed. In the tests the code is out before the drop, but a closed connection carries
// no data that tells the race detector so. It is only for pairing: on the other connections this
// order would hide races in our own code.
func (s *fakeServer) dialPairing(ctx context.Context, network, address string) (net.Conn, error) {
	conn, err := s.dial(ctx, network, address)
	if err != nil {
		return nil, err
	}
	return pairingConn{conn, s}, nil
}

// pairingConn takes the server lock once a read fails, the same one drop takes.
type pairingConn struct {
	net.Conn
	server *fakeServer
}

func (c pairingConn) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	if err != nil {
		c.server.mu.Lock()
		c.server.mu.Unlock()
	}
	return n, err
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func (s *fakeServer) count(next http.RoundTripper) http.RoundTripper {
	return roundTripper(func(request *http.Request) (*http.Response, error) {
		s.set(func(s *fakeServer) {
			s.trying++
			s.peak = max(s.peak, s.trying)
		})
		defer s.set(func(s *fakeServer) { s.trying-- })
		return next.RoundTrip(request)
	})
}

func (s *fakeServer) connect(t *testing.T) *WhatsApp {
	t.Helper()
	w := s.newWhatsApp(t)
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	return w
}

func (s *fakeServer) serve(response http.ResponseWriter, request *http.Request) {
	conn, err := websocket.Accept(response, request, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	stream := websocket.NetConn(context.Background(), conn, websocket.MessageBinary)
	read := func(size int) []byte {
		data := make([]byte, size)
		for got := 0; got < size; {
			n, err := stream.Read(data[got:])
			if err != nil {
				return nil
			}
			got += n
		}
		return data
	}
	readFrame := func() []byte {
		size := read(3)
		if size == nil {
			return nil
		}
		return read(int(size[0])<<16 | int(size[1])<<8 | int(size[2]))
	}
	writeFrame := func(data []byte) {
		size := len(data)
		_, _ = stream.Write(append([]byte{byte(size >> 16), byte(size >> 8), byte(size)}, data...))
	}

	header := read(len(socket.WAConnHeader))
	var hello, finish waWa6.HandshakeMessage
	if header == nil || proto.Unmarshal(readFrame(), &hello) != nil || len(hello.GetClientHello().GetEphemeral()) != 32 {
		return
	}
	noise := socket.NewNoiseHandshake()
	noise.Start(socket.NoiseStartPattern, header)
	client, ephemeral := [32]byte(hello.GetClientHello().GetEphemeral()), keys.NewKeyPair()
	noise.Authenticate(client[:])
	noise.Authenticate(ephemeral.Pub[:])
	_ = noise.MixSharedSecretIntoKey(*ephemeral.Priv, client)
	static := noise.Encrypt(s.static.Pub[:])
	_ = noise.MixSharedSecretIntoKey(*s.static.Priv, client)
	answer, _ := proto.Marshal(&waWa6.HandshakeMessage{ServerHello: &waWa6.HandshakeMessage_ServerHello{
		Ephemeral: ephemeral.Pub[:], Static: static, Payload: noise.Encrypt(s.cert),
	}})
	writeFrame(answer)
	if proto.Unmarshal(readFrame(), &finish) != nil {
		return
	}
	device, err := noise.Decrypt(finish.GetClientFinish().GetStatic())
	if err != nil || len(device) != 32 {
		return
	}
	_ = noise.MixSharedSecretIntoKey(*ephemeral.Priv, [32]byte(device))
	payload, err := noise.Decrypt(finish.GetClientFinish().GetPayload())
	var login waWa6.ClientPayload
	if err != nil || proto.Unmarshal(payload, &login) != nil {
		return
	}
	// whatsmeow only derives the client side of the final keys. The server swaps them.
	salt := *(*[]byte)(unsafe.Pointer(reflect.ValueOf(noise).Elem().FieldByName("salt").UnsafeAddr()))
	secret, _ := hkdf.Extract(sha256.New, nil, salt)
	material, _ := hkdf.Expand(sha256.New, secret, "", 64)
	readKey, _ := gcmutil.Prepare(material[:32])
	writeKey, _ := gcmutil.Prepare(material[32:])
	nonce := func(counter uint32) []byte {
		return binary.BigEndian.AppendUint32(make([]byte, 8), counter)
	}
	var writing sync.Mutex
	var written uint32
	peer := &fakePeer{conn: conn, send: func(node waBinary.Node) {
		data, err := waBinary.Marshal(node)
		if err != nil {
			return
		}
		writing.Lock()
		defer writing.Unlock()
		writeFrame(writeKey.Seal(nil, nonce(written), data, nil))
		written++
	}}
	s.mu.Lock()
	s.peers[peer] = true
	s.mu.Unlock()
	defer s.set(func(s *fakeServer) { delete(s.peers, peer) })

	if login.Username == nil {
		peer.send(waBinary.Node{
			Tag: "iq", Attrs: waBinary.Attrs{"id": "pair", "type": "set", "from": types.ServerJID},
			Content: []waBinary.Node{{Tag: "pair-device", Content: []waBinary.Node{{Tag: "ref", Content: []byte("synthetic-ref")}}}},
		})
	} else if !s.muted() {
		peer.send(waBinary.Node{Tag: "success", Attrs: waBinary.Attrs{"t": strconv.FormatInt(time.Now().Unix(), 10)}})
	}
	for counter := uint32(0); ; counter++ {
		data, err := readKey.Open(nil, nonce(counter), readFrame(), nil)
		if err != nil {
			return
		}
		if data, err = waBinary.Unpack(data); err != nil {
			continue
		}
		node, err := waBinary.Unmarshal(data)
		if err != nil {
			continue
		}
		switch node.Tag {
		case "message":
			if s.receive(fmt.Sprint(node.Attrs["id"])) {
				peer.send(messageAck(node.Attrs["id"]))
			}
		case "iq":
			s.mu.Lock()
			answers, group, contactReply := s.answers, s.group, s.contactReply
			s.mu.Unlock()
			if answers != nil {
				select {
				case <-answers:
				case <-s.closed:
					return
				}
			}
			content := waBinary.Node{Tag: "count", Attrs: waBinary.Attrs{"value": "100"}}
			switch node.Attrs["xmlns"] {
			case "blocklist", "w:qr", "privacy", "w:biz", "newsletter":
				if contactReply != nil {
					content = contactReply(*node)
				}
			case "usync":
				content = deviceLists(*node)
			case "w:g2":
				if _, subgroups := node.GetOptionalChildByTag("sub_groups"); subgroups && contactReply != nil {
					content = contactReply(*node)
				} else if group != nil {
					content = *group
				}
			case "w:m":
				content = waBinary.Node{Tag: "media_conn",
					Attrs:   waBinary.Attrs{"auth": "test", "ttl": "60", "auth_ttl": "60", "max_buckets": "1"},
					Content: []waBinary.Node{{Tag: "host", Attrs: waBinary.Attrs{"hostname": "media.invalid"}}}}
			}
			peer.send(waBinary.Node{
				Tag: "iq", Attrs: waBinary.Attrs{"id": node.Attrs["id"], "type": "result", "from": types.ServerJID},
				Content: []waBinary.Node{content},
			})
			if node.Attrs["xmlns"] == "privacy" {
				s.mu.Lock()
				s.tokens++
				s.mu.Unlock()
			}
		}
	}
}

func messageAck(id any) waBinary.Node {
	return waBinary.Node{Tag: "ack", Attrs: waBinary.Attrs{
		"id": id, "class": "message", "from": types.ServerJID,
		"t": strconv.FormatInt(time.Now().Unix(), 10),
	}}
}

// receive records a message and reports whether to acknowledge it.
func (s *fakeServer) receive(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.received = append(s.received, id)
	if s.unanswered > 0 {
		s.unanswered--
		return false
	}
	return true
}

func (s *fakeServer) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.received)
}

// deviceLists answers that every user asked about has a single device.
func deviceLists(query waBinary.Node) waBinary.Node {
	usync := query.GetChildByTag("usync")
	list := usync.GetChildByTag("list")
	var users []waBinary.Node
	for _, user := range list.GetChildren() {
		users = append(users, waBinary.Node{Tag: "user", Attrs: waBinary.Attrs{"jid": user.Attrs["jid"]}, Content: []waBinary.Node{{
			Tag: "devices", Content: []waBinary.Node{{
				Tag: "device-list", Content: []waBinary.Node{{Tag: "device", Attrs: waBinary.Attrs{"id": "0"}}},
			}},
		}}})
	}
	return waBinary.Node{Tag: "usync", Content: []waBinary.Node{{Tag: "list", Content: users}}}
}

func waitUntil(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("did not happen: %s", what)
		}
	}
}

func TestSessionReadsDuringSend(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	server.set(func(s *fakeServer) { s.unanswered = 1 })
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	session := domain.Session{Name: "default"}
	sent := make(chan error, 1)
	go func() {
		_, err := w.SendText(ctx, session, domain.TextMessageRequest{To: "300000000000@lid", Text: "oi"})
		sent <- err
	}()
	waitUntil(t, "message at the server", func() bool { return len(server.messages()) == 1 })
	var reads sync.WaitGroup
	start := time.Now()
	reads.Go(func() {
		status, err := w.Status(ctx, session)
		elapsed := time.Since(start)
		t.Logf("status in %v", elapsed)
		if status != domain.SessionWorking || err != nil || elapsed >= 100*time.Millisecond {
			t.Errorf("status = %s, %v after %v", status, err, elapsed)
		}
	})
	reads.Go(func() {
		code, available, err := w.QRCode(ctx, session)
		elapsed := time.Since(start)
		t.Logf("QR in %v", elapsed)
		if available || code != "" || err != nil || elapsed >= 100*time.Millisecond {
			t.Errorf("QR available = %t, %v after %v", available, err, elapsed)
		}
	})
	select {
	case err := <-sent:
		reads.Wait()
		t.Fatalf("send returned before acknowledgement: %v", err)
	case <-time.After(5 * time.Second):
		server.send(messageAck(server.messages()[0]))
	}
	reads.Wait()
	if err := <-sent; err != nil {
		t.Fatal(err)
	}
	if got := server.messages(); len(got) != 1 {
		t.Fatalf("server received %d messages, want 1", len(got))
	}
}

func TestReleaseAbortsSilentDialAfterDrop(t *testing.T) {
	for name, release := range map[string]func(*WhatsApp) error{
		"stop":  func(w *WhatsApp) error { return w.Disconnect(context.Background(), domain.Session{}) },
		"close": func(w *WhatsApp) error { return w.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			server := newFakeServer(t)
			w := server.connect(t)
			server.set(func(s *fakeServer) { s.silent = true })
			server.drop("")
			waitUntil(t, "whatsmeow dials again", func() bool { return server.dialed() == 2 })
			// The drop is reported in parallel with the new dial.
			waitUntil(t, "the drop is reported", func() bool {
				w.mu.Lock()
				defer w.mu.Unlock()
				return !w.online.Load()
			})
			done := make(chan error, 1)
			go func() { done <- release(w) }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				server.stop()
				<-done
				t.Fatalf("%s waited for the silent dial", name)
			}
		})
	}
}

func TestStopGivesReceivedMessagesTime(t *testing.T) {
	w := newFakeServer(t).connect(t)
	canceled := make(chan struct{})
	w.mu.Lock()
	cancel := w.cancelSocket
	w.cancelSocket = sync.OnceFunc(func() { close(canceled); cancel() })
	w.mu.Unlock()
	if err := w.Disconnect(t.Context(), domain.Session{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-canceled:
		t.Fatal("stop canceled messages still in progress on a live connection")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestConnectKeepsConnectionAlreadyLoggedIn(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
		t.Fatalf("second Connect: %v", err)
	}
	if got := server.dialed(); got != 1 {
		t.Fatalf("dials = %d, want 1: a good connection was replaced", got)
	}
}

// A failed logout can leave a connection that belongs to no attempt and is about to end.
func TestConnectReplacesConnectionWithoutOwner(t *testing.T) {
	server := newFakeServer(t)
	w := server.connect(t)
	w.mu.Lock()
	cancel := w.cancelSocket
	w.cancelSocket = nil
	w.mu.Unlock()
	defer cancel()
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
		t.Fatalf("second Connect: %v", err)
	}
	if got := server.dialed(); got != 2 {
		t.Fatalf("dials = %d, want 2", got)
	}
}

// WhatsApp answers 401 when the phone removed the device. Only a new device can pair again.
func TestRemovedDevicePairsAgainAfterLogoutOrRestart(t *testing.T) {
	for _, restart := range []bool{false, true} {
		server := newFakeServer(t)
		dir, session := t.TempDir(), domain.Session{Name: "default", Status: domain.SessionFailed}
		pool := NewWhatsAppPool(dir)
		t.Cleanup(func() { _ = pool.Close() })
		w, err := pool.client(t.Context(), session.Name)
		if err != nil {
			t.Fatal(err)
		}
		server.pair(t, w)
		// Run whatsmeow's own handling of the answer here, so the deletion is done on return.
		w.client.DangerousInternals().HandleConnectFailure(t.Context(), &waBinary.Node{
			Tag: "failure", Attrs: waBinary.Attrs{"reason": "401"},
		})
		err = pool.Connect(t.Context(), session)
		if !errors.Is(err, ErrCannotReconnect) || !errors.Is(err, store.ErrDeviceDeleted) {
			t.Fatalf("Connect with a removed device = %v, want %v", err, store.ErrDeviceDeleted)
		}

		if restart {
			if err := pool.Close(); err != nil {
				t.Fatal(err)
			}
			pool = NewWhatsAppPool(dir)
		} else if err := pool.Logout(t.Context(), session); err != nil {
			t.Fatalf("Logout: %v", err)
		}
		if w, err = pool.client(t.Context(), session.Name); err != nil {
			t.Fatal(err)
		}
		server.route(w)
		if err := pool.Connect(t.Context(), session); err != nil {
			t.Fatalf("Connect (restart %t): %v", restart, err)
		}
		waitUntil(t, "a new QR code", func() bool {
			_, ready, _ := pool.QRCode(t.Context(), session)
			return ready
		})
	}
}

func TestNewPairingForgetsAnEarlierRefusal(t *testing.T) {
	server := newFakeServer(t)
	w, err := NewWhatsApp(t.Context(), filepath.Join(t.TempDir(), "whatsapp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	server.route(w)
	w.handleEvent(&events.ClientOutdated{})
	if err := w.Connect(t.Context(), domain.Session{Name: "default"}); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "a QR code", func() bool {
		_, ready, _ := w.QRCode(t.Context(), domain.Session{})
		return ready
	})
	if status, err := w.Status(t.Context(), domain.Session{}); err != nil || status != domain.SessionStarting {
		t.Fatalf("status while pairing = %s, %v, want %s", status, err, domain.SessionStarting)
	}
	server.drop("")
	waitUntil(t, "the pairing ends and a new start is possible", func() bool {
		status, _ := w.Status(t.Context(), domain.Session{})
		return status == domain.SessionStopped
	})
}

func TestPackageCannotReachTheRealNetwork(t *testing.T) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	_, err := transport.DialContext(t.Context(), "tcp", "web.whatsapp.com:443")
	if err == nil || !strings.Contains(err.Error(), "must not reach") {
		t.Fatalf("dial = %v, want a refusal", err)
	}
}

// The exported names below let the engine_test package drive the session manager over this server.
type FakeServer = fakeServer

var NewFakeServer = newFakeServer

// SetGroupReply configures the synthetic group before the client connects.
func (s *fakeServer) SetGroupReply(group waBinary.Node) {
	s.set(func(s *fakeServer) { s.group = &group })
}

func (s *fakeServer) MessageCount() int { return len(s.messages()) }

// Check the exact outgoing protobuf saved by whatsmeow for retries.
func (p *WhatsAppPool) SentExpiration(t *testing.T, session string, chat types.JID, id string) uint32 {
	t.Helper()
	store := p.existing(session).client.Store.EventBuffer
	format, data, err := store.GetOutgoingEvent(t.Context(), chat, types.EmptyJID, id)
	if err != nil || format != "wa" || len(data) == 0 {
		t.Fatalf("outgoing event: format=%q err=%v", format, err)
	}
	var msg waE2E.Message
	if err := proto.Unmarshal(data, &msg); err != nil {
		t.Fatal(err)
	}
	return contentContext(&msg, false).GetExpiration()
}

func (s *fakeServer) SetSilent(silent bool) {
	s.set(func(s *fakeServer) {
		if s.silent && !silent {
			close(s.lifted)
			s.lifted = make(chan struct{})
		}
		s.silent = silent
	})
}
func (s *fakeServer) SetRefuse(refuse bool) { s.set(func(s *fakeServer) { s.refuse = refuse }) }
func (s *fakeServer) Dialed() int           { return s.dialed() }
func (s *fakeServer) Drop()                 { s.drop("") }
func (s *fakeServer) SendStreamError(code string) {
	s.send(streamError(code))
}

// PeakAttempts is the largest number of connection attempts that were in progress at once.
func (s *fakeServer) PeakAttempts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peak
}

// LateDisconnected delivers whatsmeow's "disconnected" event after the session is already back,
// which happens when the goroutine that carries it runs late.
func (s *fakeServer) LateDisconnected(pool *WhatsAppPool, name string) {
	pool.existing(name).handleEvent(&events.Disconnected{})
}

// Fail answers like a refused login. The connection stays open until Drop, so that a busy machine
// cannot lose the answer.
func (s *fakeServer) Fail(reason string) {
	s.send(waBinary.Node{Tag: "failure", Attrs: waBinary.Attrs{"reason": reason}})
}

func (s *fakeServer) SetMute(mute bool) { s.set(func(s *fakeServer) { s.mute = mute }) }

func (s *fakeServer) muted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mute
}

// LateConnected delivers whatsmeow's "connected" event after its connection is gone, which
// happens when the two questions whatsmeow asks the server before it are cut by a drop.
func (s *fakeServer) LateConnected(pool *WhatsAppPool, name string) {
	pool.existing(name).handleEvent(&events.Connected{})
}

// Client returns the pool's client for name, routed to the server and, when pair is set, given a
// synthetic device.
func (s *fakeServer) Client(t *testing.T, pool *WhatsAppPool, name string, pair bool) {
	t.Helper()
	w, err := pool.client(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
	if pair {
		s.pair(t, w)
	} else {
		s.route(w)
	}
}
