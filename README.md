<div align="center">

# GraceChat

**`nc localhost 6767`. Pick a name. Message anyone by their port. `Ctrl+C` shuts it down cleanly.**

A minimal TCP chat server in Go, written to show graceful shutdown, goroutine cleanup<br>
and message routing between concurrent clients in a single file.

![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![Dependencies](https://img.shields.io/badge/dependencies-0-brightgreen)
![Lines](https://img.shields.io/badge/main.go-~270%20lines-informational)
![License: MIT](https://img.shields.io/badge/license-MIT-blue)

</div>

---

## Why

Starting a TCP server in Go takes three lines. Stopping one properly is the hard part: you have to stop accepting, unblock readers that are waiting on the network, wait for every goroutine, and only then close the channel they write to. GraceChat is a small, readable example of getting that order right.

## How it works

```
 client (nc) ──┐                         ┌──────────────────────────┐
 client (nc) ──┼──► accept loop ──► one goroutine per client        │
 client (nc) ──┘                         │  name, then "to: ... message: ..."
                                         └────────────┬─────────────┘
                                                      ▼
                                       msgBroker (buffered channel, 128)
                                                      │
                                                      ▼
                                       broker goroutine: look up target in
                                       the hub (map + RWMutex), write to it
```

Reads use a 1-second deadline in a loop, so every client goroutine notices shutdown within a second, even when the client is idle.

## Try it

**1. Start the server**

```bash
git clone https://github.com/SULTE4/gracechat.git
cd gracechat
go run .
# tcp chat start working...
```

It listens on port `6767`.

**2. Connect two clients** in two terminals

```bash
nc 127.0.0.1 6767
```

```text
Welcome! You are connected from: 127.0.0.1:59366
Enter your name
alice
Expected format: "to: 1234 message: hello world"
```

**3. Send a message** using the other client's port (from its welcome line)

```text
to: 59368 message: hello bob
```

The other terminal gets:

```text
message from addr: 127.0.0.1:59366, alice: hello bob
```

Unknown targets get `user not found`. Names must be at least 3 characters.

**4. Stop it** with `Ctrl+C`

```text
2026/10/13 20:36:07 shutting down...
tcp chat stopped
```

## Graceful shutdown, in order

1. `signal.NotifyContext` cancels the context on `SIGINT` / `SIGTERM`
2. Close the listener, so no new connections are accepted
3. Close every client socket
4. Wait for all client goroutines (`sync.WaitGroup`)
5. Close the message broker channel, which is now safe because no writer is left
6. Wait for the broker goroutine to drain, then exit

Writes have a 2-second deadline, so one stuck client can't block the broker.

## Limitations

- Targets are addressed as `127.0.0.1:<port>`, so messaging works between clients on the same machine.
- No broadcast, rooms or history. It's a teaching example, not a chat product.

## License

[MIT](LICENSE)
