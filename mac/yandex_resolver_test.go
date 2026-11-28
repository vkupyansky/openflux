//go:build darwin

package yandex

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// This is a local DNS boundary: no system resolver or external server is used.
// net.Pipe deliberately exercises the stdlib resolver's DNS-over-TCP framing.
func browserResolver(t *testing.T, address [4]byte, calls *atomic.Int32) *net.Resolver {
	t.Helper()
	var replies sync.WaitGroup
	t.Cleanup(replies.Wait)
	return &net.Resolver{
		PreferGo: true,
		Dial: func(context.Context, string, string) (net.Conn, error) {
			calls.Add(1)
			client, server := net.Pipe()
			replies.Add(1)
			go func() {
				defer replies.Done()
				defer server.Close()
				if err := server.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Error(err)
					return
				}
				var size [2]byte
				if _, err := io.ReadFull(server, size[:]); err != nil {
					return
				}
				query := make([]byte, binary.BigEndian.Uint16(size[:]))
				if _, err := io.ReadFull(server, query); err != nil {
					t.Error(err)
					return
				}
				var request dnsmessage.Message
				if err := request.Unpack(query); err != nil || len(request.Questions) != 1 {
					t.Errorf("invalid isolated DNS query: %v", err)
					return
				}
				question := request.Questions[0]
				response := dnsmessage.Message{
					Header:    dnsmessage.Header{ID: request.ID, Response: true, RecursionAvailable: true},
					Questions: request.Questions,
				}
				if question.Type == dnsmessage.TypeA {
					response.Answers = []dnsmessage.Resource{{
						Header: dnsmessage.ResourceHeader{Name: question.Name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET, TTL: 1},
						Body:   &dnsmessage.AResource{A: address},
					}}
				}
				packet, err := response.Pack()
				if err != nil {
					t.Error(err)
					return
				}
				binary.BigEndian.PutUint16(size[:], uint16(len(packet)))
				if _, err := server.Write(append(size[:], packet...)); err != nil {
					t.Error(err)
				}
			}()
			return client, nil
		},
	}
}

func TestBrowserYandexDialUsesResolverInstalledAfterInit(t *testing.T) {
	oldResolver := net.DefaultResolver
	t.Cleanup(func() { net.DefaultResolver = oldResolver })
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if conn != nil {
			conn.Close()
		}
		accepted <- err
	}()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	net.DefaultResolver = browserResolver(t, [4]byte{127, 0, 0, 1}, &calls)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	conn, err := dialIPv4First(ctx, "tcp", net.JoinHostPort("physical-dns.invalid", port))
	if err != nil {
		t.Fatalf("Yandex bypassed the resolver installed after initialization: %v", err)
	}
	conn.Close()
	if err := <-accepted; err != nil {
		t.Fatal(err)
	}
	if calls.Load() == 0 {
		t.Fatal("Yandex did not use the current physical resolver")
	}
	// A later resolver change must also be honored (for example on relaunch
	// after moving to another router); no previous resolver can be retained.
	var replacementCalls atomic.Int32
	net.DefaultResolver = browserResolver(t, [4]byte{192, 0, 2, 53}, &replacementCalls)
	addresses, err := lookupIPAddr(ctx, "changed-physical-dns.invalid")
	if err != nil || len(addresses) != 1 || !addresses[0].IP.Equal(net.IPv4(192, 0, 2, 53)) || replacementCalls.Load() == 0 {
		t.Fatalf("Yandex retained a replaced physical resolver: %v, %v", addresses, err)
	}
}
