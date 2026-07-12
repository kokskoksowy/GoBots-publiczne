package functions

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

func LoadProxies(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var proxies []string
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		proxy, ok := normalizeProxyLine(scanner.Text())
		if !ok {
			continue
		}
		proxies = append(proxies, proxy)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return proxies, nil
}

func normalizeProxyLine(line string) (string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", false
	}

	parts := strings.SplitN(line, ":", 4)
	if len(parts) == 4 {
		host := parts[0]
		port := parts[1]
		user := parts[2]
		pass := parts[3]
		return fmt.Sprintf("socks5://%s:%s@%s:%s", user, pass, host, port), true
	}

	if len(parts) == 2 {
		return "socks5://" + line, true
	}

	if strings.HasPrefix(line, "socks5://") || strings.HasPrefix(line, "socks5h://") {
		return line, true
	}

	return "", false
}
