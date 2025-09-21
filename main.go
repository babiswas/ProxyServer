package main

import (
	"GoProxy/Proxy"
	"flag"
	"log"
	"os"
)

func main() {
	addr := flag.String("addr", ":8080", "address to listen on")
	user := flag.String("username", "", "proxy username for basic auth (optional)")
	pass := flag.String("password", "", "proxy password for basic auth (optional)")
	flag.Parse()

	if *user != "" && *pass == "" {
		*pass = os.Getenv("PROXY_PASS")
	}

	proxy := Proxy.NewProxyServer(*addr, *user, *pass)
	if err := proxy.Start(); err != nil {
		log.Fatalf("proxy failed: %v", err)
	}
}
