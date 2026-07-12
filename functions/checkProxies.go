package functions

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/proxy"
)

func CheckProxies(proxies []string) []string {
	type result struct {
		proxy string
		ping  time.Duration
		ok    bool
	}

	results := make(chan result, len(proxies))
	var wg sync.WaitGroup
	fmt.Println("sprawdzam proxy")

	for _, proxyAddr := range proxies {
		wg.Add(1)
		go func(proxyAddr string) {
			defer wg.Done()

			ping, ok := checkProxy(proxyAddr)
			results <- result{
				proxy: proxyAddr,
				ping:  ping,
				ok:    ok,
			}
		}(proxyAddr)
	}

	go func() {
		wg.Wait()
		close(results)
	}()

	alive := make([]string, 0, len(proxies))
	minPing := time.Duration(0)
	maxPing := time.Duration(0)
	for res := range results {
		if !res.ok {
			continue
		}
		alive = append(alive, res.proxy)
		if minPing == 0 || res.ping < minPing {
			minPing = res.ping
		}
		if res.ping > maxPing {
			maxPing = res.ping
		}
	}
	if len(alive) == 0 {
		fmt.Printf("sprawdzono %d proxy, 0 dziala\n", len(proxies))
		return alive
	}
	fmt.Printf("sprawdzono %d proxy, %d dziala, ping %s-%s\n", len(proxies), len(alive), minPing, maxPing)

	return alive
}

func checkProxy(proxyAddr string) (time.Duration, bool) {
	dialer, err := buildSOCKS5Dialer(proxyAddr)
	if err != nil {
		return 0, false
	}

	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			type result struct {
				conn net.Conn
				err  error
			}

			ch := make(chan result, 1)
			go func() {
				conn, err := dialer.Dial(network, addr)
				ch <- result{conn: conn, err: err}
			}()

			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case res := <-ch:
				return res.conn, res.err
			}
		},
	}

	client := &http.Client{
		Timeout:   5 * time.Second,
		Transport: transport,
	}

	start := time.Now()
	resp, err := client.Get("http://example.com")
	if err != nil {
		return 0, false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return 0, false
	}

	return time.Since(start), true
}

func buildSOCKS5Dialer(proxyAddr string) (proxy.Dialer, error) {
	if !strings.Contains(proxyAddr, "://") {
		proxyAddr = "socks5://" + proxyAddr
	}

	proxyURL, err := url.Parse(proxyAddr)
	if err != nil || proxyURL.Host == "" {
		return nil, err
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
