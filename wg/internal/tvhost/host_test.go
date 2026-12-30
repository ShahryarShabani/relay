package tvhost

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/netstack"
)

// The TV receives just two keys. Use those to fetch a page through the real
// Windows forwarding endpoint, without a phone or a system tunnel adapter.
func TestStandaloneTVSharing(t *testing.T) {
	// Use a real LAN address. A VPN's point-to-point source address may
	// work for outbound traffic but cannot necessarily receive a LAN dial.
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	var address net.IP
	for _, nic := range interfaces {
		if nic.Flags&(net.FlagUp|net.FlagBroadcast) != net.FlagUp|net.FlagBroadcast {
			continue
		}
		addresses, err := nic.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addresses {
			if network, ok := addr.(*net.IPNet); ok && network.IP.IsGlobalUnicast() && network.IP.To4() != nil {
				address = network.IP.To4()
				break
			}
		}
		if address != nil {
			break
		}
	}
	if address == nil {
		t.Fatal("no IPv4 LAN address for the HTTP destination")
	}
	site := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "through the PC")
	}))
	site.Listener.Close()
	site.Listener, err = net.ListenTCP("tcp4", &net.TCPAddr{IP: address})
	if err != nil {
		t.Fatal(err)
	}
	site.Start()
	defer site.Close()

	socket, err := net.ListenUDP("udp4", nil)
	if err != nil {
		t.Fatal(err)
	}
	port := socket.LocalAddr().(*net.UDPAddr).Port
	socket.Close()
	control, parent := io.Pipe()
	defer parent.Close()
	ready, output := io.Pipe()
	defer ready.Close()
	done := make(chan error, 1)
	go func() {
		err := Run(control, output, port)
		output.CloseWithError(err)
		done <- err
	}()
	var keys struct{ ServerPublic, ClientPrivate string }
	if err := json.NewDecoder(ready).Decode(&keys); err != nil {
		t.Fatal("no TV credentials from host")
	}
	server, err := base64.StdEncoding.DecodeString(keys.ServerPublic)
	if err != nil {
		t.Fatal("invalid server key")
	}
	client, err := base64.StdEncoding.DecodeString(keys.ClientPrivate)
	if err != nil {
		t.Fatal("invalid TV key")
	}
	tun, network, err := netstack.CreateNetTUN([]netip.Addr{netip.MustParseAddr("10.13.38.2")}, nil, 1420)
	if err != nil {
		t.Fatal(err)
	}
	tv := device.NewDevice(tun, conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	defer tv.Close()
	config := fmt.Sprintf("private_key=%x\npublic_key=%x\nendpoint=127.0.0.1:%d\nallowed_ip=0.0.0.0/0\n", client, server, port)
	if err := tv.IpcSet(config); err != nil {
		t.Fatal("invalid TV configuration")
	}
	if err := tv.Up(); err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{DialContext: network.DialContext}
	defer transport.CloseIdleConnections()
	response, err := (&http.Client{Transport: transport, Timeout: 15 * time.Second}).Get(site.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil || string(body) != "through the PC" {
		t.Fatal("TV did not receive forwarded traffic")
	}

	parent.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("host survived its parent closing")
	}
	socket, err = net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		t.Fatal("host still owns its port", err)
	}
	socket.Close()
}
