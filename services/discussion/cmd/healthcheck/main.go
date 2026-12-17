// Probe only the fixed loopback listener in this pod, without redirects or proxies.
package main

import (
	"net/http"
	"os"
	"time"
)

func main() {
	path := "/ready"
	if len(os.Args) == 2 && os.Args[1] == "live" {
		path = "/live"
	} else if len(os.Args) != 1 {
		os.Exit(1)
	}
	client := http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("http://127.0.0.1:18087" + path)
	if err != nil {
		os.Exit(1)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
