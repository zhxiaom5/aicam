package proxy

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

type Logger interface {
	Printf(format string, v ...any)
}

type Server struct {
	config Config
	logger Logger
	dialer net.Dialer
}

func NewServer(config Config, logger Logger) *Server {
	if logger == nil {
		logger = log.Default()
	}
	return &Server{
		config: config,
		logger: logger,
		dialer: net.Dialer{Timeout: 10 * time.Second},
	}
}

func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	for {
		client, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			if netErr, ok := err.(net.Error); ok && netErr.Temporary() {
				s.logger.Printf("temporary accept error: %v", err)
				continue
			}
			return err
		}
		go s.handleConn(ctx, client)
	}
}

func (s *Server) handleConn(ctx context.Context, client net.Conn) {
	remote := client.RemoteAddr().String()
	upstream, err := s.dialer.DialContext(ctx, "tcp", s.config.UpstreamAddr())
	if err != nil {
		s.logger.Printf("upstream dial failed for %s: %v", remote, err)
		_ = client.Close()
		return
	}

	s.logger.Printf("connection opened: %s -> %s", remote, s.config.UpstreamAddr())
	var once sync.Once
	closeBoth := func() {
		_ = client.Close()
		_ = upstream.Close()
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(upstream, client)
		once.Do(closeBoth)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(client, upstream)
		once.Do(closeBoth)
	}()
	wg.Wait()
	s.logger.Printf("connection closed: %s -> %s", remote, s.config.UpstreamAddr())
}
