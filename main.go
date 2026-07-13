package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	joiningbot "GoBots/api/examples/joiningbot"
	"GoBots/functions"
)

func main() { // a witam ciebie widzę że zainteresowały cię moje boty huh?
	// to jest główny kod w nim jest prawie cała logika jak zachowuje się bot lecz tu nie znajdziesz jak bypassuje sonara lub jak wysyłane i handlowane są pakiety itp
	//więc jeżeli chciałbyś coś ulepszyć lub się za wzorować na moim kodzie bez problemu:)
	// i tak używałem troche ai bo kto by nie używał w 21 wieku i nie myśl sobie że mu napisałem "siema zrobisz mi botowanie serwerów mc z bypassem na antiboty+proxy+sotra internetowa+huj wie co napisać"

	// miło by było jakbyś mógł ulepszyć bota ale to już twoja wola (ja już sam się zajmę pakietami itp w /api masz fragment jak się robią pakiety elo)

	address := "83.168.94.248:50022"
	version := 775
	bots := 100
	debug := false
	slowJoin := false
	showIP := false
	licence := true // checkLicence(showIP)
	reader := bufio.NewReader(os.Stdin)
	message := "maszynka do botowania na naszym discordzie: https://discord.gg/93CkNkPmVh kanał #botowanie-aternosów klikasz Start i botujesz"

	hasCLIArgs := len(os.Args) > 1
	if hasCLIArgs {
		addressFlag := flag.String("address", address, "server address (host[:port])")
		versionFlag := flag.Int("version", version, "minecraft protocol version")
		botsFlag := flag.Int("bots", bots, "number of bots")
		debugFlag := flag.Bool("debug", debug, "enable debug logs")
		slowJoinFlag := flag.Bool("SlowJoin", slowJoin, "stagger bot joins")
		messageFlag := flag.String("message", message, "bot chat message")
		flag.Parse()

		address = *addressFlag
		version = *versionFlag
		bots = *botsFlag
		debug = *debugFlag
		slowJoin = *slowJoinFlag
		if licence {
			message = *messageFlag
		}
	} else {
		address = promptString(reader, "IP (host[:port])", address)
		version = promptInt(reader, "Version", version)
		bots = promptInt(reader, "Bots", bots)
		debug = promptBool(reader, "Enable debug", debug)
		slowJoin = promptBool(reader, "SlowJoin", slowJoin)
		if licence {
			message = promptString(reader, "Bots message", message)
		}
	}

	ip, port, err := resolveMinecraftAddress(address)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if showIP {
		fmt.Printf("Laczenie z %s:%s\n", ip, port)
	}

	linkNicks, err := loadLinkNicks("api/LinkNicks.json")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(linkNicks) == 0 {
		fmt.Fprintln(os.Stderr, "api/LinkNicks.json is empty")
		os.Exit(1)
	}
	if len(linkNicks) < bots {
		fmt.Fprintf(os.Stderr, "not enough linked nick/proxy pairs: need %d, got %d\n", bots, len(linkNicks))
		os.Exit(1)
	}

	pairProxies := make([]string, 0, len(linkNicks))
	for _, pair := range linkNicks {
		pairProxies = append(pairProxies, pair.Proxy)
	}
	aliveProxies := functions.CheckProxies(pairProxies)
	if len(aliveProxies) == 0 {
		fmt.Fprintln(os.Stderr, "no working proxy found")
		os.Exit(1)
	}
	aliveSet := make(map[string]struct{}, len(aliveProxies))
	for _, proxy := range aliveProxies {
		aliveSet[proxy] = struct{}{}
	}
	working := make([]linkNickEntry, 0, len(linkNicks))
	for _, pair := range linkNicks {
		if _, ok := aliveSet[pair.Proxy]; ok {
			working = append(working, pair)
		}
	}
	if len(working) < bots {
		fmt.Fprintf(os.Stderr, "not enough working linked pairs: need %d, got %d\n", bots, len(working))
		os.Exit(1)
	}

	passwords, err := loadLines("pass.txt")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if len(passwords) == 0 {
		fmt.Fprintln(os.Stderr, "pass.txt is empty")
		os.Exit(1)
	}

	rnd := rand.New(rand.NewSource(time.Now().UnixNano()))
	rnd.Shuffle(len(working), func(i, j int) {
		working[i], working[j] = working[j], working[i]
	})
	selected := working[:bots]

	if slowJoin {
		runSlowJoinQueue(ip, port, version, message, debug, passwords, selected)
		return
	}

	var wg sync.WaitGroup
	for i := 0; i < bots; i++ {
		wg.Add(1)
		pair := selected[i]
		go func(workerID int) {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "bot worker %d panic: %v\n", workerID, r)
				}
			}()
			if slowJoin {
				time.Sleep(time.Duration(workerID) * 500 * time.Millisecond)
			}
			localRnd := rand.New(rand.NewSource(time.Now().UnixNano() + int64(workerID)*7919))
			nick := pair.Nick
			proxyAddr := pair.Proxy

			for {
				func() {
					bot, err := joiningbot.CreateJoiningBot(ip, port, proxyAddr, version, nick)
					if err != nil {
						fmt.Fprintf(os.Stderr, "bot %s create error: %v\n", nick, err)
						return
					}

					bot.Debug = debug
					logged := false
					password := passwordForNick(nick, passwords)
					nextChatAt := time.Now().Add(randomChatDelay(localRnd))

					bot.On("system_chat", func(msg string) {
						defer func() {
							if r := recover(); r != nil {
								fmt.Fprintf(os.Stderr, "bot %s system_chat panic: %v\n", nick, r)
							}
						}()
						fmt.Println("system_chat: " + msg)
						lower := strings.ToLower(msg)
						if strings.Contains(lower, "voice has been silenced") {
							bot.EmitEnded("Wykryto mute")
							_ = bot.Close()
							return
						}
						if logged {
							return
						}
						if strings.Contains(lower, "register") {
							bot.Chat("/register " + password + " " + password)
							logged = true
							return
						}
						if strings.Contains(lower, "login") {
							bot.Chat("/login " + password)
							logged = true
						}
					})
					bot.On("tick", func() {
						defer func() {
							if r := recover(); r != nil {
								fmt.Fprintf(os.Stderr, "bot %s tick panic: %v\n", nick, r)
							}
						}()
						if time.Now().Before(nextChatAt) {
							return
						}
						nextChatAt = time.Now().Add(randomChatDelay(localRnd))
						bot.Chat(message)
					})
					bot.On("ended", func(reason string) {
						defer func() {
							if r := recover(); r != nil {
								fmt.Fprintf(os.Stderr, "bot %s ended panic: %v\n", nick, r)
							}
						}()
						if reason == "" {
							fmt.Printf("bot %s disconnected\n", nick)
							return
						}
						fmt.Printf("bot %s disconnected: %s\n", nick, reason)
					})

					if err := bot.Start(); err != nil {
						fmt.Fprintf(os.Stderr, "bot %s start error: %v\n", nick, err)
					}
				}()
				time.Sleep(5 * time.Second)
			}
		}(i)
	}

	wg.Wait()
}

type botJob struct {
	entry linkNickEntry
}

func runSlowJoinQueue(ip, port string, version int, message string, debug bool, passwords []string, selected []linkNickEntry) {
	queue := make(chan botJob, len(selected)*2)
	for _, entry := range selected {
		queue <- botJob{entry: entry}
	}

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()

	for range ticker.C {
		select {
		case job := <-queue:
			jobCopy := job
			go func(entry linkNickEntry) {
				defer func() {
					if r := recover(); r != nil {
						fmt.Fprintf(os.Stderr, "bot session panic (%s): %v\n", entry.Nick, r)
					}
				}()
				runBotSession(ip, port, version, message, debug, passwords, entry, rand.New(rand.NewSource(time.Now().UnixNano())), func() {
					time.AfterFunc(5*time.Second, func() {
						queue <- botJob{entry: entry}
					})
				})
			}(jobCopy.entry)
		default:
		}
	}
}

func runBotSession(ip, port string, version int, message string, debug bool, passwords []string, pair linkNickEntry, localRnd *rand.Rand, onEnded func()) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "bot %s panic: %v\n", pair.Nick, r)
		}
	}()

	nick := pair.Nick
	proxyAddr := pair.Proxy

	bot, err := joiningbot.CreateJoiningBot(ip, port, proxyAddr, version, nick)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bot %s create error: %v\n", nick, err)
		return
	}

	bot.Debug = debug
	logged := false
	password := passwordForNick(nick, passwords)
	nextChatAt := time.Now().Add(randomChatDelay(localRnd))

	bot.On("system_chat", func(msg string) {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "bot %s system_chat panic: %v\n", nick, r)
			}
		}()
		fmt.Println("system_chat: " + msg)
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "voice has been silenced") {
			bot.EmitEnded("Wykryto mute")
			_ = bot.Close()
			return
		}
		if logged {
			return
		}
		if strings.Contains(lower, "register") {
			bot.Chat("/register " + password + " " + password)
			logged = true
			return
		}
		if strings.Contains(lower, "login") {
			bot.Chat("/login " + password)
			logged = true
		}
	})
	bot.On("tick", func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "bot %s tick panic: %v\n", nick, r)
			}
		}()
		if time.Now().Before(nextChatAt) {
			return
		}
		nextChatAt = time.Now().Add(randomChatDelay(localRnd))
		bot.Chat(message)
	})
	bot.On("ended", func(reason string) {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintf(os.Stderr, "bot %s ended panic: %v\n", nick, r)
			}
		}()
		if reason == "" {
			fmt.Printf("bot %s disconnected\n", nick)
		} else {
			fmt.Printf("bot %s disconnected: %s\n", nick, reason)
		}
		if onEnded != nil {
			onEnded()
		}
	})

	if err := bot.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "bot %s start error: %v\n", nick, err)
	}
}

type linkNickEntry struct {
	Proxy string `json:"proxy"`
	Nick  string `json:"nick"`
}

func loadLinkNicks(path string) ([]linkNickEntry, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var entries []linkNickEntry
	if err := json.NewDecoder(file).Decode(&entries); err != nil {
		return nil, err
	}

	cleaned := make([]linkNickEntry, 0, len(entries))
	for _, entry := range entries {
		entry.Proxy = normalizeProxyLinkNick(strings.TrimSpace(entry.Proxy))
		entry.Nick = strings.TrimSpace(entry.Nick)
		if entry.Proxy == "" || entry.Nick == "" {
			continue
		}
		cleaned = append(cleaned, entry)
	}

	return cleaned, nil
}

func normalizeProxyLinkNick(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return ""
	}

	if strings.HasPrefix(line, "socks5://") || strings.HasPrefix(line, "socks5h://") {
		return line
	}

	parts := strings.SplitN(line, ":", 4)
	if len(parts) == 4 {
		host := strings.TrimSpace(parts[0])
		port := strings.TrimSpace(parts[1])
		user := strings.TrimSpace(parts[2])
		pass := strings.TrimSpace(parts[3])
		if host == "" || port == "" {
			return ""
		}
		return fmt.Sprintf("socks5://%s:%s@%s:%s", user, pass, host, port)
	}

	if len(parts) == 2 {
		host := strings.TrimSpace(parts[0])
		port := strings.TrimSpace(parts[1])
		if host == "" || port == "" {
			return ""
		}
		return "socks5://" + host + ":" + port
	}

	return line
}

func loadLines(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	lines := make([]string, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return lines, nil
}

func passwordForNick(nick string, passwords []string) string {
	if len(passwords) == 0 {
		return "test"
	}
	r := rand.New(rand.NewSource(time.Now().UnixNano() ^ int64(len(nick))))
	return passwords[r.Intn(len(passwords))]
}

func resolveMinecraftAddress(address string) (string, string, error) {
	if host, port, err := net.SplitHostPort(address); err == nil {
		return host, port, nil
	}

	host := strings.TrimSpace(address)
	if host == "" {
		return "", "", fmt.Errorf("empty address")
	}

	_, addrs, err := net.LookupSRV("minecraft", "tcp", host)
	if err == nil && len(addrs) > 0 {
		target := strings.TrimSuffix(addrs[0].Target, ".")
		return target, fmt.Sprintf("%d", addrs[0].Port), nil
	}

	return host, "25565", nil
}

func promptString(reader *bufio.Reader, label, def string) string {
	fmt.Printf("%s [%s]: ", label, def)
	input, err := reader.ReadString('\n')
	if err != nil {
		return def
	}
	input = strings.TrimSpace(input)
	if input == "" {
		return def
	}
	return input
}

func promptInt(reader *bufio.Reader, label string, def int) int {
	for {
		fmt.Printf("%s [%d]: ", label, def)
		input, err := reader.ReadString('\n')
		if err != nil {
			return def
		}
		input = strings.TrimSpace(input)
		if input == "" {
			return def
		}
		var value int
		if _, err := fmt.Sscanf(input, "%d", &value); err != nil {
			fmt.Println("Invalid number, try again.")
			continue
		}
		return value
	}
}

func promptBool(reader *bufio.Reader, label string, def bool) bool {
	defText := "false"
	if def {
		defText = "true"
	}
	for {
		fmt.Printf("%s [true/false] (%s): ", label, defText)
		input, err := reader.ReadString('\n')
		if err != nil {
			return def
		}
		input = strings.TrimSpace(strings.ToLower(input))
		if input == "" {
			return def
		}
		switch input {
		case "true", "t", "1", "yes", "y":
			return true
		case "false", "f", "0", "no", "n":
			return false
		default:
			fmt.Println("Invalid value, use true/false.")
		}
	}
}

func randomChatDelay(rnd *rand.Rand) time.Duration {
	// 2000-3000 ms
	return time.Duration(2000+rnd.Intn(1001)) * time.Millisecond
}

func checkLicence(showIP bool) bool {
	ok, ip := functions.CheckLicenceWithIP()
	if ip == "" {
		ip = "unknown"
	}
	status := "NIE ZWERYFIKOWANA"
	if ok {
		status = "ZWERYFIKOWANA"
	}
	if showIP {
		fmt.Printf("twoje ip: %s licencja %s\n", ip, status)
	} else {
		fmt.Printf("licencja %s\n", status)
	}
	return ok
}
