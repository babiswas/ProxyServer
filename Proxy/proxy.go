package Proxy

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"time"
)

type ProxyServer struct {
	Addr      string
	Username  string
	Password  string
	Transport *http.Transport
}

func (p *ProxyServer) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", p.handle)

	srv := &http.Server{
		Addr:         p.Addr,
		Handler:      mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 0,
		IdleTimeout:  60 * time.Second,
	}
	log.Printf("Starting proxy on %s (auth required: %v)\n", p.Addr, p.Username != "")
	return srv.ListenAndServe()
}

func (p *ProxyServer) handle(w http.ResponseWriter, req *http.Request) {
	start := time.Now()
	clientIP := clientAddr(req)

	if p.Username != "" {
		ok := checkProxyAuth(req, p.Username, p.Password)
		if !ok {
			w.Header().Set("Proxy-Authenticate", `Basic realm="Proxy"`)
			http.Error(w, "Proxy Authentication Required", http.StatusProxyAuthRequired)
			logRequest(start, clientIP, req, http.StatusProxyAuthRequired)
			return
		}
	}

	if req.Method == http.MethodConnect {
		p.handleConnect(w, req)
	} else {
		p.handleHTTP(w, req)
	}
	logRequest(start, clientIP, req, 0)
}

func (p *ProxyServer) handleConnect(w http.ResponseWriter, req *http.Request) {
	dest := req.Host
	hij, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		return
	}
	clientConn, buf, err := hij.Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}

	defer func() {
		_ = clientConn.Close()
	}()

	serverConn, err := net.DialTimeout("tcp", dest, 10*time.Second)
	if err != nil {
		msg := fmt.Sprintf("Unable to reach destination %s: %v", dest, err)
		_, _ = fmt.Fprintln(buf.Writer, "HTTP/1.1 502 Bad Gateway\r")
		_ = buf.Flush()
		log.Printf("CONNECT dial error: %v", err)
		_ = msg
		return
	}
	_, _ = fmt.Fprint(buf.Writer, "HTTP/1.1 200 Connection Established\r\n\r\n")
	_ = buf.Flush()

	go transfer(serverConn, clientConn)
	transfer(clientConn, serverConn)
}

func (p *ProxyServer) handleHTTP(w http.ResponseWriter, req *http.Request) {
	cleanRequestHeaders(req)

	if req.URL.Scheme == "" {
		req.URL.Scheme = "http"
	}
	if req.URL.Host == "" {
		req.URL.Host = req.Host
	}

	outReq := new(http.Request)
	*outReq = *req
	outReq.RequestURI = ""

	ctx, cancel := context.WithTimeout(req.Context(), 30*time.Second)
	defer cancel()
	outReq = outReq.WithContext(ctx)

	resp, err := p.Transport.RoundTrip(outReq)
	if err != nil {
		http.Error(w, "Bad Gateway: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	cleanResponseHeaders(resp)
	copyHeader(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)

	_, _ = io.Copy(w, resp.Body)
}
