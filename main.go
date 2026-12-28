package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"
)

const defaultPort = 17846

func localVersion(addr string) string {
	client := &http.Client{Timeout: 1200 * time.Millisecond, CheckRedirect: func(r *http.Request, prev []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("http://" + addr + "/api/status")
	if err != nil {
		return ""
	}
	defer res.Body.Close()
	var x Snapshot
	if res.StatusCode == 200 && json.NewDecoder(io.LimitReader(res.Body, 16000)).Decode(&x) == nil && x.Session != "" && len(x.Channels) == 3 {
		return x.Version
	}
	return ""
}
func main() {
	flag.CommandLine.SetOutput(io.Discard)
	port := flag.Int("port", defaultPort, "local port")
	hidden := flag.Bool("headless", false, "do not start desktop UI")
	flag.Parse()
	if *port < 1024 || *port > 65535 {
		return
	}
	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	site := "http://" + addr + "/"
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		if !*hidden {
			switch localVersion(addr) {
			case version:
				openWindow(site)
			case "":
				showError(fmt.Sprintf("Порт %d уже занят. Закройте другую копию чата или запустите программу с параметром -port 17847.", *port))
			default:
				showError("Уже работает другая версия «Холостяк. Чат». Завершите её кнопкой питания в окне чата и снова откройте 1.0. Текущий эфир продолжает работать.")
			}
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	h := newHub(ctx)
	go h.runDemo()
	service := &http.Server{
		Handler:           &api{hub: h, host: addr, quit: stop},
		ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 24 << 10,
		ErrorLog: log.New(io.Discard, "", 0),
	}
	go func() { _ = service.Serve(ln); stop() }()
	if !*hidden {
		runWindow(ctx, site, stop)
	} else {
		<-ctx.Done()
	}
	stop()
	t, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	_ = service.Shutdown(t)
	httpGuest.CloseIdleConnections()
}
