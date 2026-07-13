package ping

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"time"

	client "GoBots/api"
	packetbuilder "GoBots/api/packetBuilder"
	packetread "GoBots/api/packetRead"
)

type Response struct {
	JSON string
	Ping int64
}

func PingServer(ip, port, proxyAddr string, version int) (Response, error) {
	conn, err := client.Create(ip, port, proxyAddr, version)
	if err != nil {
		return Response{}, err
	}
	defer conn.Close()
	conn.State = "status"

	resultCh := make(chan Response, 1)
	errCh := make(chan error, 1)

	var (
		responseJSON string
		pingStart    time.Time
	)

	conn.On("Connect", func() {
		conn.State = "login"
		packetbuilder.Connection(conn).
			WriteVarInt(version).
			WriteString(ip).
			WriteUnsignedShort(parsePortOrPanic(port)).
			WriteVarInt(1).
			SendID(0)

		conn.State = "status"
		packetbuilder.Connection(conn).Send("ping_start", 774)
	})

	conn.OnPacketInState("status", "server_info", 774, func(data []byte) {
		jsonText, err := decodeStatusJSON(data)
		if err != nil {
			select {
			case errCh <- err:
			default:
			}
			_ = conn.Close()
			return
		}

		responseJSON = jsonText
		pingStart = time.Now()
		packetbuilder.Connection(conn).
			WriteLong(pingStart.UnixMilli()).
			Send("ping", 774)
	})

	conn.OnPacketInState("status", "ping", 774, func(data []byte) {
		_ = data
		if !pingStart.IsZero() {
			select {
			case resultCh <- Response{
				JSON: responseJSON,
				Ping: time.Since(pingStart).Milliseconds(),
			}:
			default:
			}
			_ = conn.Close()
		}
	})

	go func() {
		errCh <- conn.Start()
	}()

	select {
	case res := <-resultCh:
		return res, nil
	case err := <-errCh:
		if err != nil {
			return Response{}, err
		}
		return Response{}, errors.New("connection closed before ping completed")
	case <-time.After(10 * time.Second):
		_ = conn.Close()
		return Response{}, errors.New("ping timeout")
	}
}

func parsePortOrPanic(port string) int {
	var value int
	if _, err := fmt.Sscanf(port, "%d", &value); err != nil {
		panic(fmt.Errorf("invalid port: %s", port))
	}
	return value
}

func decodeStatusJSON(data []byte) (string, error) {
	reader := bufio.NewReader(bytes.NewReader(data))
	length, err := packetread.ReadVarInt(reader)
	if err != nil {
		return "", err
	}

	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		return "", err
	}

	return string(payload), nil
}
