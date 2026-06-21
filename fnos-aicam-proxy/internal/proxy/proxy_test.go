package proxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

type discardLogger struct{}

func (discardLogger) Printf(string, ...any) {}

func TestProxyForwardsTCPBothWays(t *testing.T) {
	upstream := startLineServer(t)
	proxyListener := listenLocal(t)

	cfg := Config{
		ListenHost:   "127.0.0.1",
		ListenPort:   proxyListener.Addr().(*net.TCPAddr).Port,
		UpstreamHost: "127.0.0.1",
		UpstreamPort: upstream.Addr().(*net.TCPAddr).Port,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		if err := NewServer(cfg, discardLogger{}).Serve(ctx, proxyListener); err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	}()

	conn, err := net.DialTimeout("tcp", cfg.ListenAddr(), time.Second)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("ping\n")); err != nil {
		t.Fatalf("write to proxy: %v", err)
	}
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read from proxy: %v", err)
	}
	if got, want := line, "upstream:ping\n"; got != want {
		t.Fatalf("response = %q, want %q", got, want)
	}
}

func TestUpstreamFailureClosesClientAndKeepsListenerAlive(t *testing.T) {
	deadUpstream := listenLocal(t)
	upstreamPort := deadUpstream.Addr().(*net.TCPAddr).Port
	if err := deadUpstream.Close(); err != nil {
		t.Fatalf("close upstream listener: %v", err)
	}

	proxyListener := listenLocal(t)
	cfg := Config{
		ListenHost:   "127.0.0.1",
		ListenPort:   proxyListener.Addr().(*net.TCPAddr).Port,
		UpstreamHost: "127.0.0.1",
		UpstreamPort: upstreamPort,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		if err := NewServer(cfg, discardLogger{}).Serve(ctx, proxyListener); err != nil {
			t.Errorf("Serve returned error: %v", err)
		}
	}()

	for i := 0; i < 2; i++ {
		conn, err := net.DialTimeout("tcp", cfg.ListenAddr(), time.Second)
		if err != nil {
			t.Fatalf("dial proxy attempt %d: %v", i+1, err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		_, err = io.ReadAll(conn)
		_ = conn.Close()
		if err != nil && !isClosedRead(err) {
			t.Fatalf("read after upstream failure attempt %d: %v", i+1, err)
		}
	}
}

func startLineServer(t *testing.T) net.Listener {
	t.Helper()
	listener := listenLocal(t)
	t.Cleanup(func() {
		_ = listener.Close()
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				line, err := bufio.NewReader(conn).ReadString('\n')
				if err != nil {
					return
				}
				_, _ = conn.Write([]byte("upstream:" + line))
			}(conn)
		}
	}()
	return listener
}

func listenLocal(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	return listener
}

func isClosedRead(err error) bool {
	if errors.Is(err, io.EOF) {
		return true
	}
	message := err.Error()
	return strings.Contains(message, "connection reset") || strings.Contains(message, "use of closed network connection")
}
