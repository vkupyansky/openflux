//go:build darwin

package netbind

import (
	"context"
	"errors"
	"net"
	"syscall"
	"testing"
)

func pionBoundIndex(t *testing.T, conn syscall.Conn) int {
	t.Helper()
	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	var index int
	var socketErr error
	if err := raw.Control(func(fd uintptr) {
		address, err := syscall.Getsockname(int(fd))
		if err != nil {
			socketErr = err
			return
		}
		switch address.(type) {
		case *syscall.SockaddrInet4:
			index, socketErr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_BOUND_IF)
		case *syscall.SockaddrInet6:
			index, socketErr = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_BOUND_IF)
		default:
			socketErr = errors.New("ICE socket did not use IPv4 or IPv6")
		}
	}); err != nil {
		t.Fatal(err)
	}
	if socketErr != nil {
		t.Fatal(socketErr)
	}
	return index
}

func TestPionPhysicalNetBindsICESocketsWithoutChangingSystemDefaults(t *testing.T) {
	iface, err := net.InterfaceByName("en0")
	if err != nil {
		t.Fatal(err)
	}
	resolver := net.DefaultResolver
	physical, err := PionPhysicalNet()
	if err != nil {
		t.Fatal(err)
	}
	if net.DefaultResolver != resolver {
		t.Fatal("constructing Pion network changed the process DNS resolver")
	}

	packet, err := physical.ListenPacket("udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packet.Close()
	if got := pionBoundIndex(t, packet.(syscall.Conn)); got != iface.Index {
		t.Fatalf("ICE packet socket bound to interface %d, want en0=%d", got, iface.Index)
	}
	genericPacket, err := physical.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer genericPacket.Close()
	if got := pionBoundIndex(t, genericPacket.(syscall.Conn)); got != iface.Index {
		t.Fatalf("generic ICE UDP socket bound to interface %d, want en0=%d", got, iface.Index)
	}

	udp, err := physical.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	defer udp.Close()
	if got := pionBoundIndex(t, udp.(syscall.Conn)); got != iface.Index {
		t.Fatalf("ICE UDP socket bound to interface %d, want en0=%d", got, iface.Index)
	}

	listener, err := physical.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if got := pionBoundIndex(t, listener.(syscall.Conn)); got != iface.Index {
		t.Fatalf("ICE TCP socket bound to interface %d, want en0=%d", got, iface.Index)
	}
	genericListener, err := physical.ListenTCP("tcp", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer genericListener.Close()
	if got := pionBoundIndex(t, genericListener.(syscall.Conn)); got != iface.Index {
		t.Fatalf("generic ICE TCP socket bound to interface %d, want en0=%d", got, iface.Index)
	}

	configured, err := physical.CreateListenConfig(nil).ListenPacket(context.Background(), "udp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer configured.Close()
	if got := pionBoundIndex(t, configured.(syscall.Conn)); got != iface.Index {
		t.Fatalf("ICE configured listener bound to interface %d, want en0=%d", got, iface.Index)
	}
}

func TestPionPhysicalNetPreservesDialControlAndRejectsMissingRemote(t *testing.T) {
	physical, err := PionPhysicalNet()
	if err != nil {
		t.Fatal(err)
	}
	refused := errors.New("stop before network traffic")
	called := 0
	dialer := physical.CreateDialer(&net.Dialer{Control: func(_, _ string, _ syscall.RawConn) error {
		called++
		return refused
	}})
	if _, err := dialer.Dial("udp4", "192.0.2.1:9"); !errors.Is(err, refused) || called != 1 {
		t.Fatalf("existing dial control was lost: err=%v calls=%d", err, called)
	}
	contextCalls, ignoredCalls := 0, 0
	contextDialer := physical.CreateDialer(&net.Dialer{
		Control: func(_, _ string, _ syscall.RawConn) error {
			ignoredCalls++
			return nil
		},
		ControlContext: func(_ context.Context, _, _ string, _ syscall.RawConn) error {
			contextCalls++
			return refused
		},
	})
	if _, err := contextDialer.Dial("udp4", "192.0.2.1:9"); !errors.Is(err, refused) || contextCalls != 1 || ignoredCalls != 0 {
		t.Fatalf("existing context dial control was lost: err=%v contextCalls=%d ignoredCalls=%d", err, contextCalls, ignoredCalls)
	}
	if _, err := physical.DialUDP("udp4", nil, nil); err == nil {
		t.Fatal("ICE UDP dial accepted a missing remote address")
	}
	if _, err := physical.DialTCP("tcp4", nil, nil); err == nil {
		t.Fatal("ICE TCP dial accepted a missing remote address")
	}
}
