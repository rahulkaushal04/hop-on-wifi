// Hop-on creates a temporary Wi-Fi on your own router, shares it by QR code, and takes it back.
//
// It runs on a computer on your home network and serves a small web app. That computer signs in
// to the router; phones use the same app, protected by a PIN. See README.md and CONTRIBUTING.md.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/rahulkaushal04/hop-on-wifi/passes"
	"github.com/rahulkaushal04/hop-on-wifi/router"
	"github.com/rahulkaushal04/hop-on-wifi/web"
)

// expiryCheckInterval is how often passes that are due get switched off.
const expiryCheckInterval = 30 * time.Second

// recheckInterval is how often the passes are compared with the router.
const recheckInterval = 5 * time.Minute

// addressCheckInterval is how often this computer's home address is looked up again.
const addressCheckInterval = 30 * time.Second

func main() {
	routerURL := flag.String("router", "https://192.168.1.1", "router address")
	port := flag.Int("port", 8765, "port for the Hop-on screen")
	dataDir := flag.String("data", "", "folder for the PIN and pass names (default: your config folder)")
	flag.Parse()

	if *dataDir == "" {
		configDir, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*dataDir = filepath.Join(configDir, "hop-on")
	}
	certificateFile := filepath.Join(*dataDir, "router-certificate.json")
	manager, err := passes.New(filepath.Join(*dataDir, "passes.json"), func(user, password string) (router.Router, error) {
		return router.SignIn(*routerURL, user, password, certificateFile)
	})
	if err != nil {
		log.Fatal(err)
	}

	// The phone listener needs the server, and the server needs the listener's address.
	var server *web.Server
	phones := &phoneAccess{port: *port, handler: func() http.Handler { return server },
		findIP: func() string {
			if !router.AtHome(*routerURL, certificateFile) {
				return ""
			}
			return homeNetworkIP(*routerURL)
		}}
	phones.Refresh() // only finds the address: phone access is not switched on yet
	server, err = web.New(web.Config{
		Passes: manager, PINFile: filepath.Join(*dataDir, "pin.json"), PhoneHost: phones.Address, OpenPhone: phones.Open,
		Detect: func() (string, error) { return router.Detect(*routerURL, certificateFile) },
	})
	if err != nil {
		log.Fatal(err)
	}

	address := fmt.Sprintf("127.0.0.1:%d", *port)
	localListener, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Hop-on is running. Open http://%s  (Ctrl+C to stop)\n", address)
	// Phones are only listened for once a PIN exists.
	if server.HasPIN() {
		if err := phones.Open(); err != nil {
			log.Print(err)
		}
	}
	go removeExpiredPasses(manager)
	go recheckPasses(manager)
	go followAddressChanges(phones, manager)
	log.Fatal(newHTTPServer(server).Serve(localListener))
}

// homeNetworkIP is this computer's address on the router's network. Choosing the route to the
// router means Hop-on never listens on a VPN or another network. It returns "" if there is none.
func homeNetworkIP(routerURL string) string {
	parsed, err := url.Parse(routerURL)
	if err != nil {
		return ""
	}
	// A UDP "connection" sends nothing; it only makes the system pick the outgoing address.
	conn, err := net.Dial("udp", net.JoinHostPort(parsed.Hostname(), "80"))
	if err != nil {
		return ""
	}
	defer conn.Close()
	ip := conn.LocalAddr().(*net.UDPAddr).IP
	if !ip.IsPrivate() {
		return ""
	}
	return ip.String()
}

// newHTTPServer has no write timeout on purpose: the live-update stream stays open.
func newHTTPServer(handler http.Handler) *http.Server {
	return &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second}
}

// followAddressChanges runs for as long as the program does.
func followAddressChanges(phones *phoneAccess, manager *passes.Manager) {
	for range time.Tick(addressCheckInterval) {
		changed, err := phones.Refresh()
		if err != nil {
			log.Print("listening for phones: ", err)
		}
		if changed {
			manager.NotifyScreens() // Settings shows the address
		}
	}
}

// removeExpiredPasses runs for as long as the program does.
func removeExpiredPasses(manager *passes.Manager) {
	for range time.Tick(expiryCheckInterval) {
		if err := manager.Expire(); err != nil {
			log.Print("removing an expired pass: ", err)
		}
	}
}

// recheckPasses runs for as long as the program does.
func recheckPasses(manager *passes.Manager) {
	for range time.Tick(recheckInterval) {
		if err := manager.Recheck(); err != nil {
			log.Print("checking passes: ", err)
		}
	}
}
