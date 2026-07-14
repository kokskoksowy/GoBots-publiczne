package functions

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	packetbuilder "GoBots/api/packetBuilder"
	packetread "GoBots/api/packetRead"
	translator "GoBots/api/translator"

	"golang.org/x/net/proxy"
)

type PacketStateCarrier interface {
	GetProtocol() int
	GetState() string
}

type ConnectHandler func()
type PacketHandler func(protocol int, data []byte)
type EndedHandler func(reason string)
type TickHandler func()
type ChatHandler func(message string)
type SystemChatHandler func(message string)
type PacketNameHandler func(data []byte)
type statePacketHandler struct {
	state   string
	handler PacketNameHandler
}

type Bot struct {
	net.Conn

	Protocol             int
	Intent               int
	Name                 string
	UUID                 [16]byte
	X                    float64
	Y                    float64
	Z                    float64
	Yaw                  float32
	Pitch                float32
	EntityID             int
	Riding               string
	OnGround             bool
	Health               float32
	LastStateID          int
	Debug                bool
	State                string
	ComprestionThreshold int
	mu                   sync.RWMutex
	connectFns           []ConnectHandler
	endedFns             []EndedHandler
	packetInFns          []PacketHandler
	packetOutFns         []PacketHandler
	tickFns              []TickHandler
	chatFns              []ChatHandler
	systemChatFns        []SystemChatHandler
	packetFns            map[string][]statePacketHandler
	startOnce            sync.Once
	endedOnce            sync.Once
	incomingWarnings     []string
}

func CreateBot(proxyAddr, ip, port, name string, protocol int, intent int) (*Bot, error) {
	dialer, err := buildBotSOCKS5Dialer(proxyAddr)
	if err != nil {
		return nil, err
	}

	target := net.JoinHostPort(ip, port)
	conn, err := dialer.Dial("tcp", target)
	if err != nil {
		return nil, err
	}

	_ = name

	bot := &Bot{
		Conn:                 conn,
		Protocol:             protocol,
		Intent:               intent,
		Name:                 name,
		Debug:                true,
		OnGround:             true,
		ComprestionThreshold: -1,
		packetFns:            map[string][]statePacketHandler{},
	}

	registerDisconnect := func(data []byte) {
		reason := FormatDisconnectReasonBytes(data)
		if reason == "" {
			if decoded, err := packetread.ReadString(bytes.NewReader(data)); err == nil {
				reason = FormatDisconnectReason(decoded)
			}
		}
		bot.emitEnded(reason)
		_ = bot.Close()
	}
	bot.OnPacketInState("login", "disconnect", registerDisconnect, 774)
	bot.OnPacketInState("configuration", "disconnect", registerDisconnect, 774)
	bot.OnPacketInState("play", "kick_disconnect", registerDisconnect, 774)

	return bot, nil
}

func (b *Bot) emitEnded(reason string) {
	b.endedOnce.Do(func() {
		b.mu.RLock()
		endedFns := append([]EndedHandler(nil), b.endedFns...)
		b.mu.RUnlock()
		for _, fn := range endedFns {
			fn(reason)
		}
	})
}

func (b *Bot) EmitEnded(reason string) {
	b.emitEnded(reason)
}

func (b *Bot) GetProtocol() int {
	return b.Protocol
}

func (b *Bot) OnPacketInState(state, packetName string, handler func([]byte), supportedProtocol int) {
	if state == "" {
		log.Fatalf("error: empty state for packet %q", packetName)
	}
	if packetName == "" {
		log.Fatalf("error: empty packet name")
	}
	if translator.StringToProtocol(packetName, b.Protocol, state, "in") < 0 {
		log.Fatalf("error: packet %q does not exist in state %q for protocol %d", packetName, state, b.Protocol)
	}

	// Check compatibility for incoming packet handlers: if the provided
	// supportedProtocol group doesn't include the bot's actual protocol,
	// register a warning to be printed once at startup.
	if entry, found := translator.FindCompatibilityEntry(packetName, supportedProtocol, state, "in"); found {
		supported := false
		for _, v := range entry.Versions {
			if v == b.Protocol {
				supported = true
				break
			}
		}
		if !supported {
			minV, maxV := entry.Versions[0], entry.Versions[0]
			for _, v := range entry.Versions {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
			}
			warning := fmt.Sprintf("INCOMING packet %s state %s nie jest kompatybilny z %d wspiera tylko %d - %d", packetName, state, b.Protocol, minV, maxV)
			b.mu.Lock()
			exists := false
			for _, w := range b.incomingWarnings {
				if w == warning {
					exists = true
					break
				}
			}
			if !exists {
				b.incomingWarnings = append(b.incomingWarnings, warning)
			}
			b.mu.Unlock()
		}
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.packetFns[packetName] = append(b.packetFns[packetName], statePacketHandler{
		state:   state,
		handler: handler,
	})
}

// OnPacketInStateCandidates registers a handler for an incoming packet name in a
// given state and accepts multiple visual supportedProtocol tags. It will
// record compatibility warnings for each candidate but register the handler
// only once to avoid duplicate invocations.
func (b *Bot) OnPacketInStateCandidates(state, packetName string, handler func([]byte), supportedProtocols []int) {
	if state == "" {
		log.Fatalf("error: empty state for packet %q", packetName)
	}
	if packetName == "" {
		log.Fatalf("error: empty packet name")
	}
	if translator.StringToProtocol(packetName, b.Protocol, state, "in") < 0 {
		log.Fatalf("error: packet %q does not exist in state %q for protocol %d", packetName, state, b.Protocol)
	}

	// If any candidate group includes the bot's current protocol, prefer it and
	// do not emit a warning. If none include the current protocol, emit a
	// single warning (and still register the handler using one of the
	// candidate listeners).
	var (
		foundAnyEntry      = false
		compatibleFound    = false
		firstEntryMin      int
		firstEntryMax      int
		firstEntryRecorded = false
	)

	for _, supportedProtocol := range supportedProtocols {
		if entry, found := translator.FindCompatibilityEntry(packetName, supportedProtocol, state, "in"); found {
			foundAnyEntry = true
			// compute min/max for this entry for potential warning
			minV, maxV := entry.Versions[0], entry.Versions[0]
			for _, v := range entry.Versions {
				if v < minV {
					minV = v
				}
				if v > maxV {
					maxV = v
				}
				if v == b.Protocol {
					compatibleFound = true
				}
			}
			if !firstEntryRecorded {
				firstEntryMin = minV
				firstEntryMax = maxV
				firstEntryRecorded = true
			}
			if compatibleFound {
				break
			}
		}
	}

	if !compatibleFound && foundAnyEntry {
		warning := fmt.Sprintf("INCOMING packet %s state %s nie jest kompatybilny z %d wspiera tylko %d - %d", packetName, state, b.Protocol, firstEntryMin, firstEntryMax)
		b.mu.Lock()
		exists := false
		for _, w := range b.incomingWarnings {
			if w == warning {
				exists = true
				break
			}
		}
		if !exists {
			b.incomingWarnings = append(b.incomingWarnings, warning)
		}
		b.mu.Unlock()
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	b.packetFns[packetName] = append(b.packetFns[packetName], statePacketHandler{
		state:   state,
		handler: handler,
	})
}

func (b *Bot) GetState() string {
	return b.State
}

func (b *Bot) GetCompressionThreshold() int {
	return b.ComprestionThreshold
}

func (b *Bot) Chat(message string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return
	}
	if strings.HasPrefix(message, "/") {
		command := strings.TrimSpace(strings.TrimPrefix(message, "/"))
		if command == "" {
			return
		}
		packetbuilder.Connection(b).
			WriteString(command).
			Send("chat_command", 774)
		return
	}
	if len(message) > 256 {
		message = message[:256]
	}

	var saltBytes [8]byte
	if _, err := rand.Read(saltBytes[:]); err != nil {
		panic(err)
	}
	salt := int64(binaryBigEndianUint64(saltBytes[:]))
	timestamp := time.Now().UnixMilli()

	bldr := packetbuilder.Connection(b)
	bldr.WriteString(message).
		WriteLong(timestamp).
		WriteLong(salt).
		// Signature absent (Prefixed Optional Byte Array)
		WriteBool(false).
		// Message Count
		WriteVarInt(0).
		// Acknowledged Fixed BitSet (20 bits = 3 bytes)
		WriteUByte(0x00).
		WriteUByte(0x00).
		WriteUByte(0x00).
		// Checksum (0 is invalid, use 1)
		WriteUByte(0x01)

	// Choose the best visual tag from candidates (prefer compatible with bot.Protocol)
	bldr.SendWithCandidates("chat_message", []int{774, 772})
}

func binaryBigEndianUint64(b []byte) uint64 {
	_ = b[7]
	return uint64(b[0])<<56 |
		uint64(b[1])<<48 |
		uint64(b[2])<<40 |
		uint64(b[3])<<32 |
		uint64(b[4])<<24 |
		uint64(b[5])<<16 |
		uint64(b[6])<<8 |
		uint64(b[7])
}

func (b *Bot) On(event string, handler interface{}) {
	switch event {
	case "Connect", "Connected":
		fn, ok := handler.(func())
		if !ok {
			panic(errors.New("Connect handler must be func()"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.connectFns = append(b.connectFns, fn)
	case "Ended", "ended":
		fn, ok := handler.(func(string))
		if !ok {
			panic(errors.New("Ended handler must be func(string)"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.endedFns = append(b.endedFns, fn)
	case "PacketIn", "Packet":
		fn, ok := handler.(func(int, []byte))
		if !ok {
			panic(errors.New("PacketIn handler must be func(int, []byte)"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.packetInFns = append(b.packetInFns, fn)
	case "PacketOut":
		fn, ok := handler.(func(int, []byte))
		if !ok {
			panic(errors.New("PacketOut handler must be func(int, []byte)"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.packetOutFns = append(b.packetOutFns, fn)
	case "Tick", "tick":
		fn, ok := handler.(func())
		if !ok {
			panic(errors.New("Tick handler must be func()"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.tickFns = append(b.tickFns, fn)
	case "Chat", "chat":
		fn, ok := handler.(func(string))
		if !ok {
			panic(errors.New("Chat handler must be func(string)"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.chatFns = append(b.chatFns, fn)
	case "system_chat", "SystemChat":
		fn, ok := handler.(func(string))
		if !ok {
			panic(errors.New("system_chat handler must be func(string)"))
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		b.systemChatFns = append(b.systemChatFns, fn)
	default:
		panic(fmt.Errorf("unknown event: %s", event))
	}
}

func (b *Bot) PacketOut(protocol int, data []byte) {
	b.mu.RLock()
	packetOutFns := append([]PacketHandler(nil), b.packetOutFns...)
	b.mu.RUnlock()

	for _, fn := range packetOutFns {
		fn(protocol, data)
	}
}

func (b *Bot) Start() error {
	var startErr error
	b.startOnce.Do(func() {
		startErr = b.run()
	})
	return startErr
}

func (b *Bot) run() error {
	b.mu.RLock()
	connectFns := append([]ConnectHandler(nil), b.connectFns...)
	b.mu.RUnlock()

	reader := bufio.NewReader(b.Conn)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	stopTick := make(chan struct{})
	playLoginReceived := false
	defer func() {
		close(stopTick)
		b.emitEnded("")
	}()

	go func() {
		for {
			select {
			case <-stopTick:
				return
			case <-ticker.C:
				if !playLoginReceived {
					continue
				}
				b.mu.RLock()
				tickFns := append([]TickHandler(nil), b.tickFns...)
				b.mu.RUnlock()
				for _, fn := range tickFns {
					fn()
				}
			}
		}
	}()

	for _, fn := range connectFns {
		fn()
	}

	// Print incoming compatibility warnings once at startup
	b.mu.Lock()
	warnings := append([]string(nil), b.incomingWarnings...)
	b.incomingWarnings = nil
	b.mu.Unlock()
	for _, w := range warnings {
		fmt.Println(w)
	}

	for {
		packetID, data, err := packetread.ReadPacket(reader, b.ComprestionThreshold)
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}

		packetName := translator.ProtocolToString(packetID, b.Protocol, b.State, "in")
		if packetName == "" {
			log.Fatalf("error: unknown incoming packet id 0x%x in state %q for protocol %d", packetID, b.State, b.Protocol)
		}
		if b.State == "play" && packetName == "login" {
			playLoginReceived = true
		}
		b.mu.RLock()
		packetInFns := append([]PacketHandler(nil), b.packetInFns...)
		stateHandlers := append([]statePacketHandler(nil), b.packetFns[packetName]...)
		b.mu.RUnlock()

		for _, fn := range packetInFns {
			fn(packetID, data)
		}
		if b.State == "play" && packetName == "player_chat" {
			b.mu.RLock()
			chatFns := append([]ChatHandler(nil), b.chatFns...)
			b.mu.RUnlock()
			for _, fn := range chatFns {
				fn("test")
			}
		}
		if b.State == "play" && packetName == "system_chat" {
			msg := parseSystemChatMessage(data)
			b.mu.RLock()
			systemChatFns := append([]SystemChatHandler(nil), b.systemChatFns...)
			b.mu.RUnlock()
			for _, fn := range systemChatFns {
				fn(msg)
			}
		}

		for _, sh := range stateHandlers {
			if sh.state == b.State {
				sh.handler(data)
			}
		}
	}
}

func buildBotSOCKS5Dialer(proxyAddr string) (proxy.Dialer, error) {
	if !strings.Contains(proxyAddr, "://") {
		proxyAddr = "socks5://" + proxyAddr
	}

	proxyURL, err := url.Parse(proxyAddr)
	if err != nil || proxyURL.Host == "" {
		return nil, fmt.Errorf("invalid proxy address: %s", proxyAddr)
	}

	var auth *proxy.Auth
	if proxyURL.User != nil {
		password, _ := proxyURL.User.Password()
		auth = &proxy.Auth{
			User:     proxyURL.User.Username(),
			Password: password,
		}
	}

	return proxy.SOCKS5("tcp", proxyURL.Host, auth, proxy.Direct)
}

func parseSystemChatMessage(data []byte) string {
	if len(data) == 0 {
		return ""
	}

	// Newer protocol variants can encode Text Component as binary/NBT payload.
	if msg := FormatDisconnectReasonBytes(data); msg != "" {
		return msg
	}

	message, err := packetread.ReadString(bytes.NewReader(data))
	if err != nil {
		return ""
	}

	decoded := DecodeJSONReason(message)
	if decoded != "" {
		return decoded
	}
	return message
}
