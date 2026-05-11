package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	welcomeMessage = "Welcome! You are connected from: %s\n"
)

type hub struct {
	mu        sync.RWMutex
	pool      map[string]user
	msgBroker chan message
}

func (h *hub) addUser(u user) {
	h.mu.Lock()
	h.pool[u.addr] = u
	h.mu.Unlock()
}

func (h *hub) removeUser(addr string) {
	h.mu.Lock()
	delete(h.pool, addr)
	h.mu.Unlock()
}

func (h *hub) getUser(addr string) (user, bool) {
	h.mu.RLock()
	u, ok := h.pool[addr]
	h.mu.RUnlock()
	return u, ok
}

func (h *hub) closeAllConnections() {
	h.mu.RLock()
	conns := make([]net.Conn, 0, len(h.pool))
	for _, u := range h.pool {
		conns = append(conns, u.conn)
	}
	h.mu.RUnlock()

	for _, conn := range conns {
		_ = conn.Close()
	}
}

func (h *hub) messageTransfer() {
	for msg := range h.msgBroker {
		user, exist := h.getUser(msg.to.addr)
		if !exist {
			log.Println("user not found, message: ", msg)
			_ = writeWithDeadline(msg.from.conn, []byte("user not found\n"))
			continue
		}
		if err := writeWithDeadline(user.conn, msg.Format()); err != nil {
			log.Printf("write failed to %s: %v", user.addr, err)
		}
	}
}

func (h *hub) firstHandshake() {}

type user struct {
	conn net.Conn
	addr string
	name string
}

type message struct {
	from    user
	to      user
	message string
}

func (m *message) Format() []byte {
	return fmt.Appendf(nil, "message from addr: %s, %s: %s\n", m.from.addr, m.from.name, m.message)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	h := hub{
		pool:      make(map[string]user),
		msgBroker: make(chan message, 128),
	}

	listener, err := net.Listen("tcp", ":6767")
	if err != nil {
		log.Fatal(err)
	}

	var (
		clientsWG sync.WaitGroup
		brokerWG  sync.WaitGroup
	)

	brokerWG.Add(1)
	go func() {
		defer brokerWG.Done()
		h.messageTransfer()
	}()

	clientsWG.Add(1)
	go func() {
		defer clientsWG.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
					return
				}
				log.Println("accept error:", err)
				continue
			}
			clientsWG.Add(1)
			go func(c net.Conn) {
				defer clientsWG.Done()
				h.chatListener(ctx, c)
			}(conn)
		}
	}()

	fmt.Println("tcp chat start working...")

	<-ctx.Done()
	log.Println("shutting down...")

	_ = listener.Close()
	h.closeAllConnections()

	clientsWG.Wait()
	close(h.msgBroker)
	brokerWG.Wait()
	fmt.Println("tcp chat stopped")
}

func (h *hub) chatListener(ctx context.Context, conn net.Conn) {
	buf := make([]byte, 4096)
	defer conn.Close()

	if err := writeWithDeadline(conn, fmt.Appendf(nil, welcomeMessage, conn.RemoteAddr())); err != nil {
		return
	}

	name := make([]byte, 67)
	var n int
	for n < 3 {
		if err := writeWithDeadline(conn, []byte("Enter your name\n")); err != nil {
			return
		}
		readN, err := readWithContext(ctx, conn, name)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, io.EOF) {
				log.Printf("name read error at: %s, %v\n", conn.RemoteAddr(), err)
			}
			return
		}
		n = readN
		if n > 0 && name[n-1] == '\n' {
			n--
		}
		if n > 0 && name[n-1] == '\r' {
			n--
		}
		if n < 3 {
			_ = writeWithDeadline(conn, []byte("Name cannot be less 3 characters\n"))
		}
	}
	if err := writeWithDeadline(conn, []byte("Expected format: \"to: 1234 message: hello world\"\n")); err != nil {
		return
	}

	newUser := user{
		conn: conn,
		addr: conn.RemoteAddr().String(),
		name: strings.TrimSpace(string(name[:n])),
	}

	h.addUser(newUser)
	defer func() {
		h.removeUser(newUser.addr)
	}()
	for {
		n, err := readWithContext(ctx, conn, buf)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, io.EOF) {
				log.Printf("error at: %s, %s\n", conn.RemoteAddr(), err)
			}
			return
		}
		msg := h.handleMessage(newUser, buf[:n], n)
		select {
		case h.msgBroker <- msg:
		case <-ctx.Done():
			return
		}
	}
}

func (h *hub) handleMessage(u user, buf []byte, n int) message {
	input := string(buf[:n])

	var msg message
	msg.from = u

	// Optimized parsing using strings.Cut
	// Expected format: "to: 127.0.0.1:1234 message: hello world"
	const toPrefix = "to: "
	const msgPrefix = " message: "

	if strings.HasPrefix(input, toPrefix) {
		// Remove "to: " and split by " message: "
		rest := input[len(toPrefix):]
		toAddr, content, found := strings.Cut(rest, msgPrefix)

		if found {
			msg.to = user{addr: "127.0.0.1:" + strings.TrimSpace(toAddr)}
			msg.message = strings.TrimSpace(content)
		}
	}

	return msg
}

func readWithContext(ctx context.Context, conn net.Conn, buf []byte) (int, error) {
	for {
		if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			return 0, err
		}
		n, err := conn.Read(buf)
		if err == nil {
			return n, nil
		}
		netErr, ok := err.(net.Error)
		if !ok || !netErr.Timeout() {
			return 0, err
		}
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
	}
}

func writeWithDeadline(conn net.Conn, buf []byte) error {
	if err := conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return err
	}
	_, err := conn.Write(buf)
	return err
}
