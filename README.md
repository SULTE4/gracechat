# GraceChat

A minimal TCP chat server in Go that demonstrates graceful shutdown, safe goroutine cleanup, and basic message routing.

## Why this exists

You can use this project to learn practical concurrent server patterns:
- handling multiple TCP clients
- sending messages between connected users
- shutting down cleanly on `SIGINT` / `SIGTERM`

## Quick start

### Prerequisites

- Go (matching `go.mod`)
- `nc` (netcat) for local testing

### Run the server

```bash
go run ./tcpserver
```

The server listens on `127.0.0.1:6767`.

## Try it with two clients

Open two terminals and connect both clients:

```bash
nc 127.0.0.1 6767
```

Each client enters a name, then sends a message in this format:

```text
to: 54321 message: hello
```

Use the target client's port (`54321` in this example) from their `nc` connection.

## Graceful shutdown behavior

When you press `Ctrl+C`, the server:
1. Stops accepting new connections
2. Closes active client sockets
3. Waits for client goroutines to exit
4. Drains and closes the message broker
5. Exits cleanly

## Project structure

- `tcpserver/main.go` — TCP server, hub, client handlers, shutdown flow
