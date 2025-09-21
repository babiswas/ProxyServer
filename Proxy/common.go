package Proxy

import (
	"encoding/base64"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"time"
)

func copyHeader(dst, src http.Header) {
	for k := range src {
		for _, v := range src.Values(k) {
			dst.Add(k, v)
		}
	}
}

func cleanRequestHeaders(req *http.Request) {
	hopHeaders := []string{
		"Proxy-Connection", "Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	}
	for _, h := range hopHeaders {
		req.Header.Del(h)
	}
	req.Header.Del("Proxy-Authorization")
}

func cleanResponseHeaders(resp *http.Response) {
	hopHeaders := []string{
		"Proxy-Connection", "Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
	}
	for _, h := range hopHeaders {
		resp.Header.Del(h)
	}
}

func clientAddr(r *http.Request) string {
	if r.RemoteAddr != "" {
		return r.RemoteAddr
	}
	return "unknown"
}

func logRequest(start time.Time, client string, req *http.Request, status int) {
	duration := time.Since(start)
	if status == 0 {
		log.Printf("%s -> %s %s %s (streaming) %v", client, req.Method, req.Host, req.URL, duration)
	} else {
		log.Printf("%s -> %s %s %s %d %v", client, req.Method, req.Host, req.URL, status, duration)
	}
}

func checkProxyAuth(req *http.Request, user, pass string) bool {
	pa := req.Header.Get("Proxy-Authorization")
	if pa == "" {
		return false
	}
	parts := strings.Fields(pa)
	if len(parts) != 2 {
		return false
	}
	if strings.ToLower(parts[0]) != "basic" {
		return false
	}
	decoded, err := base64.StdEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	up := string(decoded)
	expected := user + ":" + pass
	return up == expected
}

func transfer(dst net.Conn, src net.Conn) {
	defer dst.Close()
	defer src.Close()
	_, _ = io.Copy(dst, src)
}

func NewProxyServer(addr, user, pass string) *ProxyServer {
	tr := &http.Transport{
		Proxy:                 nil, // We act as the final proxy
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &ProxyServer{
		Addr:      addr,
		Username:  user,
		Password:  pass,
		Transport: tr,
	}
}
