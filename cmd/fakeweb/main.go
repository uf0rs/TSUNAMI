// fakeweb — тестовый HTTP/HTTPS-сервер для проверки StressForge.
//
//	:18080 — HTTP
//	:18443 — HTTPS (самоподписанный сертификат генерируется на лету)
//
// Большая очередь accept (Go/SOMAXCONN) — корректно принимает Slowloris
// и прочие методы с множеством соединений. Печатает STATS каждые 5 с.
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

var (
	httpReqs atomic.Int64
	tlsReqs  atomic.Int64
)

func handler(count *atomic.Int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count.Add(1)
		io.Copy(io.Discard, io.LimitReader(r.Body, 4<<20))
		w.Header().Set("Server", "StressForge-FakeWeb")
		w.Header().Set("Content-Type", "text/plain")
		w.Write([]byte("ok"))
	})
}

// selfSigned — самоподписанный сертификат для localhost/127.0.0.1.
func selfSigned() (tls.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, err
	}
	tmpl := x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "StressForge FakeWeb"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		IsCA:                  true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

func main() {
	// HTTP
	go func() {
		srv := &http.Server{Addr: ":18080", Handler: handler(&httpReqs)}
		fmt.Println("fakeweb http  :18080")
		if err := srv.ListenAndServe(); err != nil {
			fmt.Println("http error:", err)
		}
	}()

	// HTTPS
	cert, err := selfSigned()
	if err != nil {
		fmt.Println("cert error:", err)
		return
	}
	go func() {
		srv := &http.Server{
			Addr:      ":18443",
			Handler:   handler(&tlsReqs),
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}},
		}
		fmt.Println("fakeweb https :18443")
		if err := srv.ListenAndServeTLS("", ""); err != nil {
			fmt.Println("https error:", err)
		}
	}()

	fmt.Println("fake web server running (18080 http, 18443 https)")
	for range time.Tick(5 * time.Second) {
		fmt.Printf("STATS http=%d tls=%d\n", httpReqs.Load(), tlsReqs.Load())
	}
}
