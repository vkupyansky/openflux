//go:build darwin

package netbind

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func browserIsolateDefaults(t *testing.T) {
	t.Helper()
	oldCurrent := current.Load()
	oldHTTP, oldWS, oldDNS := http.DefaultTransport, websocket.DefaultDialer, net.DefaultResolver
	transportCopy := http.DefaultTransport.(*http.Transport).Clone()
	transportCopy.Proxy = nil
	http.DefaultTransport = transportCopy
	wsCopy := *websocket.DefaultDialer
	wsCopy.Proxy = nil
	websocket.DefaultDialer = &wsCopy
	t.Cleanup(func() {
		transportCopy.CloseIdleConnections()
		current.Store(oldCurrent)
		http.DefaultTransport, websocket.DefaultDialer, net.DefaultResolver = oldHTTP, oldWS, oldDNS
	})
}

func TestBrowserDefaultsBindHTTPWebSocketAndDNS(t *testing.T) {
	browserIsolateDefaults(t)
	refused := errors.New("physical binding refused")
	calls := make(chan string, 16)
	install(func(_, address string, _ syscall.RawConn) error {
		calls <- address
		return refused
	})
	if err := BindResolver("192.0.2.53:53"); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("a rejected physical dial reached the peer")
	}))
	defer server.Close()
	if _, err := (&http.Client{Timeout: time.Second}).Get(server.URL); !errors.Is(err, refused) {
		t.Fatalf("HTTP did not enforce the binding: %v", err)
	}
	if _, _, err := websocket.DefaultDialer.Dial("ws"+server.URL[4:], nil); !errors.Is(err, refused) {
		t.Fatalf("WebSocket did not enforce the binding: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// Exercise the stdlib resolver's real socket dial callback directly. A
	// complete LookupIPAddr also starts asynchronous search-domain retries,
	// which would outlive an intentionally failed test dial on some Macs.
	for _, network := range []string{"udp", "tcp"} {
		if _, err := net.DefaultResolver.Dial(ctx, network, "127.0.0.1:53"); !errors.Is(err, refused) {
			t.Fatalf("%s DNS did not enforce the binding: %v", network, err)
		}
	}
	close(calls)
	var local, physicalDNS int
	for address := range calls {
		if address == "192.0.2.53:53" {
			physicalDNS++
		} else {
			local++
		}
	}
	if local != 2 || physicalDNS != 2 {
		t.Fatalf("default dial coverage: HTTP/WS=%d physicalDNS=%d", local, physicalDNS)
	}
}

func TestBrowserPhysicalDNSHasNoSystemFallback(t *testing.T) {
	browserIsolateDefaults(t)
	current.Store(nil)
	if err := BindResolver("192.0.2.53:53"); err == nil {
		t.Fatal("physical DNS accepted before interface binding")
	}
	refused := errors.New("refuse before sending a DNS packet")
	var destination string
	install(func(_, address string, _ syscall.RawConn) error { destination = address; return refused })
	for _, address := range []string{"", "192.168.0.1", "localhost:53", "127.0.0.1:53", "0.0.0.0:53", "224.0.0.1:53", "192.168.0.1:0", "192.168.0.1:65536", "192.168.0.1:text", "[fe80::1%utun1]:53"} {
		if err := BindResolver(address); err == nil {
			t.Fatalf("invalid physical DNS accepted: %q", address)
		}
	}
	if err := BindResolver("192.0.2.53:53"); err != nil {
		t.Fatal(err)
	}
	if _, err := net.DefaultResolver.Dial(context.Background(), "udp", "127.0.0.1:53"); !errors.Is(err, refused) {
		t.Fatalf("physical DNS did not fail closed: %v", err)
	}
	if destination != "192.0.2.53:53" {
		t.Fatalf("DNS used the system address instead of its explicit address: %s", destination)
	}
}

func TestBrowserDarwinSocketBindingOptions(t *testing.T) {
	iface, err := net.InterfaceByName("en0")
	if err != nil {
		t.Fatal(err)
	}
	aborted := errors.New("abort before connecting")
	for _, test := range []struct {
		network, address string
		level, option    int
	}{
		{"tcp4", "192.0.2.1:443", syscall.IPPROTO_IP, syscall.IP_BOUND_IF},
		{"udp4", "192.0.2.1:53", syscall.IPPROTO_IP, syscall.IP_BOUND_IF},
		{"tcp6", "[2001:db8::1]:443", syscall.IPPROTO_IPV6, syscall.IPV6_BOUND_IF},
		{"udp6", "[2001:db8::1]:53", syscall.IPPROTO_IPV6, syscall.IPV6_BOUND_IF},
	} {
		t.Run(test.network, func(t *testing.T) {
			called := false
			dialer := net.Dialer{Control: func(network, _ string, raw syscall.RawConn) error {
				called = true
				if err := darwinBindSocket(network, raw, iface.Index); err != nil {
					return err
				}
				var index int
				var optionErr error
				if err := raw.Control(func(fd uintptr) { index, optionErr = syscall.GetsockoptInt(int(fd), test.level, test.option) }); err != nil {
					return err
				}
				if optionErr != nil {
					return optionErr
				}
				if index != iface.Index {
					return errors.New("socket bound to the wrong interface")
				}
				return aborted
			}}
			if _, err := dialer.Dial(test.network, test.address); !errors.Is(err, aborted) || !called {
				t.Fatalf("interface binding did not reach its verified socket option: %v", err)
			}
		})
	}
	invalid := net.Dialer{Control: func(network, _ string, raw syscall.RawConn) error {
		return darwinBindSocket(network, raw, 0x7fffffff)
	}}
	if conn, err := invalid.Dial("tcp4", "192.0.2.1:443"); err == nil {
		conn.Close()
		t.Fatal("invalid binding fell back to an unbound connection")
	}
}

type browserNeverRaw struct{}

func (browserNeverRaw) Control(func(uintptr)) error    { panic("loopback was bound") }
func (browserNeverRaw) Read(func(uintptr) bool) error  { panic("unexpected raw read") }
func (browserNeverRaw) Write(func(uintptr) bool) error { panic("unexpected raw write") }

func TestBrowserLoopbackAndInterfaceContract(t *testing.T) {
	for _, address := range []string{"127.0.0.1:21983", "[::1]:21983"} {
		if err := darwinEn0Control("tcp4", address, browserNeverRaw{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := darwinEn0Control("unix", "/tmp/test.sock", browserNeverRaw{}); err != nil {
		t.Fatal(err)
	}
	for _, iface := range []*net.Interface{
		nil, {Name: "utun1", Index: 1, Flags: net.FlagUp},
		{Name: "en0", Index: 0, Flags: net.FlagUp}, {Name: "en0", Index: 1},
		{Name: "en0", Index: 1, Flags: net.FlagUp | net.FlagLoopback},
	} {
		if err := validateEn0(iface); err == nil {
			t.Fatal("nonphysical or unavailable en0 accepted")
		}
	}
	if err := validateEn0(&net.Interface{Name: "en0", Index: 1, Flags: net.FlagUp}); err != nil {
		t.Fatal(err)
	}
}
