// Package server broadcasts state lines to unix-socket clients and reads
// action requests back.
package server

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"visor/internal/state"
)

// Handler executes one action. "refresh" is handled by the caller too; the
// server just forwards everything.
type Handler func(ctx context.Context, action, arg string) (string, error)

type Server struct {
	ln      net.Listener
	handle  Handler
	mu      sync.Mutex
	clients map[*client]struct{}
	last    []byte
}

type client struct {
	conn net.Conn
	mu   sync.Mutex // serialises writes: broadcasts and action results
}

func (c *client) write(b []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	_, err := c.conn.Write(b)
	return err
}

func New(ln net.Listener, h Handler) *Server {
	return &Server{ln: ln, handle: h, clients: map[*client]struct{}{}}
}

// Serve accepts clients until ctx is cancelled or the listener closes.
func (s *Server) Serve(ctx context.Context) error {
	go func() { <-ctx.Done(); _ = s.ln.Close() }()
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		c := &client{conn: conn}
		s.mu.Lock()
		s.clients[c] = struct{}{}
		last := s.last
		s.mu.Unlock()
		if last != nil {
			_ = c.write(last) // new clients get the latest state immediately
		}
		go s.read(ctx, c)
	}
}

// Broadcast sends one state to every client, dropping clients that stall.
func (s *Server) Broadcast(st *state.State) {
	b, err := json.Marshal(st)
	if err != nil {
		slog.Error("marshal state", "err", err)
		return
	}
	b = append(b, '\n')
	s.mu.Lock()
	s.last = b
	cs := make([]*client, 0, len(s.clients))
	for c := range s.clients {
		cs = append(cs, c)
	}
	s.mu.Unlock()
	for _, c := range cs {
		if c.write(b) != nil {
			s.drop(c)
		}
	}
}

func (s *Server) drop(c *client) {
	s.mu.Lock()
	delete(s.clients, c)
	s.mu.Unlock()
	_ = c.conn.Close()
}

func (s *Server) read(ctx context.Context, c *client) {
	defer s.drop(c)
	sc := bufio.NewScanner(c.conn)
	for sc.Scan() {
		var req struct{ Action, Arg string }
		if json.Unmarshal(sc.Bytes(), &req) != nil || req.Action == "" {
			continue
		}
		go func() {
			out, err := s.handle(ctx, req.Action, req.Arg)
			res := state.Result{Type: "result", Action: req.Action, Arg: req.Arg, OK: err == nil, Output: out}
			if err != nil && out == "" {
				res.Output = err.Error()
			}
			b, _ := json.Marshal(res)
			_ = c.write(append(b, '\n'))
		}()
	}
}
