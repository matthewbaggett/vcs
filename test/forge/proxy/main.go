//go:build live

// Command proxy gives a throwaway forge an https address inside a CI job. The job cannot publish
// a port or mount a file on the server, so the server speaks http and the job ends the TLS.
package main

import (
	"flag"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

func main() {
	listen := flag.String("listen", "", "the address to answer https on")
	upstream := flag.String("upstream", "", "the http address of the forge")
	cert := flag.String("cert", "", "the certificate file")
	key := flag.String("key", "", "the key file")
	flag.Parse()

	to, err := url.Parse(*upstream)
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{
		Addr:              *listen,
		ReadHeaderTimeout: 30 * time.Second,
		Handler: &httputil.ReverseProxy{
			Rewrite: func(r *httputil.ProxyRequest) {
				r.SetURL(to)
				r.Out.Host = r.In.Host
			},
		},
	}
	log.Fatal(server.ListenAndServeTLS(*cert, *key))
}
