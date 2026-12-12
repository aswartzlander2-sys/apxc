package main

// The apx wire protocol, client half. See the apx server's proto.js for the full description:
// SSH-like host key (Ed25519, pinned on first connect) + fresh X25519 per connection +
// AES-256-GCM frames. apxc never runs any of the app: it signs in, then relays keys and screen.

import (
	"bufio"
	"context"
	"net/http"
	"strconv"

	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/coder/websocket"
	"io"
	"net"
	"strings"
	"sync"
	"time"
)

// something accepted the connection but never spoke apx (e.g. a relay with no forwarding for the port)
var errNotApx = errors.New("not an apx server")

const (
	tJSON = 1
	tData = 2
	tSize = 3
)

var magic = []byte("APX1")

type Conn struct {
	c           net.Conn
	r           *bufio.Reader
	out, in     cipher.AEAD
	sendN, recN uint64
	wmu         sync.Mutex
	HostKey     ed25519.PublicKey
}

func Fingerprint(pub []byte) string {
	h := sha256.Sum256(pub)
	return "SHA256:" + strings.TrimRight(base64.StdEncoding.EncodeToString(h[:]), "=")
}

// Dial opens a TCP connection and runs the handshake. The host key is returned for pinning.
func Dial(addr string, timeout time.Duration) (*Conn, error) {
	c, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return handshake(c)
}

// DialWeb runs the same session inside a WebSocket (wss://host:port/apx, then ws://), for servers
// behind web proxies that only pass web traffic.
func DialWeb(host string, port int, timeout time.Duration) (*Conn, error) {
	var last error
	for _, scheme := range []string{"wss", "ws"} {
		u := fmt.Sprintf("%s://%s/apx", scheme, net.JoinHostPort(host, strconv.Itoa(port)))
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		ws, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: http.Header{"User-Agent": {"apxc/" + Version}}})
		cancel()
		if err != nil {
			last = err
			continue
		}
		ws.SetReadLimit(2 << 20)
		c := websocket.NetConn(context.Background(), ws, websocket.MessageBinary)
		conn, err := handshake(c)
		if err == nil {
			return conn, nil
		}
		last = err
	}
	return nil, last
}

func handshake(c net.Conn) (*Conn, error) {
	var err error
	c.SetDeadline(time.Now().Add(8 * time.Second))
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		c.Close()
		return nil, err
	}
	cEph := eph.PublicKey().Bytes()
	if _, err := c.Write(append(append([]byte{}, magic...), cEph...)); err != nil {
		c.Close()
		return nil, err
	}
	r := bufio.NewReader(c)
	hs := make([]byte, 4+32+32+64)
	if _, err := io.ReadFull(r, hs); err != nil {
		c.Close()
		return nil, errNotApx
	}
	if string(hs[:4]) != string(magic) {
		c.Close()
		return nil, errNotApx
	}
	sEph, host, sig := hs[4:36], ed25519.PublicKey(append([]byte{}, hs[36:68]...)), hs[68:]
	transcript := append(append([]byte("apx-handshake-v1"), cEph...), sEph...)
	if !ed25519.Verify(host, transcript, sig) {
		c.Close()
		return nil, errors.New("the server's identity check failed")
	}
	peer, err := ecdh.X25519().NewPublicKey(sEph)
	if err != nil {
		c.Close()
		return nil, err
	}
	shared, err := eph.ECDH(peer)
	if err != nil {
		c.Close()
		return nil, err
	}
	salt := sha256.Sum256(transcript)
	kOut, _ := hkdf.Key(sha256.New, shared, salt[:], "apx c2s", 32)
	kIn, _ := hkdf.Key(sha256.New, shared, salt[:], "apx s2c", 32)
	mk := func(k []byte) cipher.AEAD { b, _ := aes.NewCipher(k); g, _ := cipher.NewGCM(b); return g }
	c.SetDeadline(time.Time{})
	return &Conn{c: c, r: r, out: mk(kOut), in: mk(kIn), HostKey: host}, nil
}

func (k *Conn) Send(t byte, payload []byte) error {
	k.wmu.Lock()
	defer k.wmu.Unlock()
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint64(nonce[4:], k.sendN)
	k.sendN++
	ct := k.out.Seal(nil, nonce, append([]byte{t}, payload...), nil)
	frame := make([]byte, 4+len(ct))
	binary.BigEndian.PutUint32(frame, uint32(len(ct)))
	copy(frame[4:], ct)
	_, err := k.c.Write(frame)
	return err
}

func (k *Conn) JSON(v any) error {
	b, _ := json.Marshal(v)
	return k.Send(tJSON, b)
}

func (k *Conn) Size(cols, rows int) error {
	b := make([]byte, 4)
	binary.BigEndian.PutUint16(b, uint16(cols))
	binary.BigEndian.PutUint16(b[2:], uint16(rows))
	return k.Send(tSize, b)
}

func (k *Conn) Recv() (byte, []byte, error) {
	var lb [4]byte
	if _, err := io.ReadFull(k.r, lb[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(lb[:])
	if n > (1<<20)+64 {
		return 0, nil, fmt.Errorf("frame too large")
	}
	ct := make([]byte, n)
	if _, err := io.ReadFull(k.r, ct); err != nil {
		return 0, nil, err
	}
	nonce := make([]byte, 12)
	binary.BigEndian.PutUint64(nonce[4:], k.recN)
	k.recN++
	pt, err := k.in.Open(nil, nonce, ct, nil)
	if err != nil || len(pt) < 1 {
		return 0, nil, errors.New("the connection was tampered with")
	}
	return pt[0], pt[1:], nil
}

// RecvJSON waits for the next control message (terminal bytes before sign-in are ignored).
func (k *Conn) RecvJSON(timeout time.Duration) (map[string]any, error) {
	if timeout > 0 {
		k.c.SetReadDeadline(time.Now().Add(timeout))
		defer k.c.SetReadDeadline(time.Time{})
	}
	for {
		t, p, err := k.Recv()
		if err != nil {
			return nil, err
		}
		if t != tJSON {
			continue
		}
		var m map[string]any
		if json.Unmarshal(p, &m) == nil {
			return m, nil
		}
	}
}

func (k *Conn) Close() { k.c.Close() }
