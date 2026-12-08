package dnstunnel

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

// query builds a minimal DNS query for name.
func query(id uint16, name string) []byte {
	msg := make([]byte, 12)
	binary.BigEndian.PutUint16(msg[0:2], id)
	msg[2] = 0x01 // RD
	binary.BigEndian.PutUint16(msg[4:6], 1)
	for _, label := range splitLabels(name) {
		msg = append(msg, byte(len(label)))
		msg = append(msg, label...)
	}
	msg = append(msg, 0, 0, 16, 0, 1) // root, TXT, IN
	return msg
}

func splitLabels(name string) []string {
	var labels []string
	start := 0
	for i := 0; i <= len(name); i++ {
		if i == len(name) || name[i] == '.' {
			if i > start {
				labels = append(labels, name[start:i])
			}
			start = i + 1
		}
	}
	return labels
}

func TestQuestionName(t *testing.T) {
	name, ok := questionName(query(7, "AbC.t.Example.COM"))
	if !ok || name != "abc.t.example.com" {
		t.Fatalf("questionName = %q, %v", name, ok)
	}
	if _, ok := questionName([]byte{1, 2, 3}); ok {
		t.Fatal("short message parsed")
	}
	// A pointer loop must not hang.
	loop := query(1, "x")
	loop = append(loop[:12], 0xC0, 12)
	if _, ok := questionName(loop); ok {
		t.Fatal("pointer loop parsed")
	}
}

func TestRefused(t *testing.T) {
	q := query(0xBEEF, "a.example.org")
	r := refused(q)
	if binary.BigEndian.Uint16(r[0:2]) != 0xBEEF {
		t.Fatal("id not kept")
	}
	if r[2]&0x80 == 0 || r[3]&0x0F != 5 {
		t.Fatalf("not a REFUSED answer: %x %x", r[2], r[3])
	}
	if binary.BigEndian.Uint16(r[4:6]) != 1 || len(r) != len(q) {
		t.Fatal("question not echoed")
	}
}

type echoZone struct{ tag byte }

func (e *echoZone) handleUDP(q []byte, _ *net.UDPAddr, reply func([]byte)) {
	reply(append(append([]byte(nil), q...), e.tag))
}
func (e *echoZone) handleTCP(q []byte) []byte { return append(append([]byte(nil), q...), e.tag) }

func TestSharedListenerRoutesByZone(t *testing.T) {
	// A fake upstream for zones nobody serves here.
	upstream, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer upstream.Close()
	go func() {
		buf := make([]byte, 512)
		for {
			n, from, err := upstream.ReadFromUDP(buf)
			if err != nil {
				return
			}
			upstream.WriteToUDP(append(append([]byte(nil), buf[:n]...), 'U'), from)
		}
	}()

	probe, _ := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	addr := probe.LocalAddr().String()
	probe.Close()

	logger := log.NewNOPFactory().Logger()
	a, b := &echoZone{tag: 'A'}, &echoZone{tag: 'B'}
	s1, err := acquire(addr, []string{"t.example.com"}, a, upstream.LocalAddr().String(), logger)
	if err != nil {
		t.Fatal(err)
	}
	s2, err := acquire(addr, []string{"deep.t.example.com"}, b, "", logger)
	if err != nil {
		t.Fatal(err)
	}
	if s1 != s2 {
		t.Fatal("two tunnels on one address must share the listener")
	}
	if _, err := acquire(addr, []string{"t.example.com"}, &echoZone{}, "", logger); err == nil {
		t.Fatal("a zone was served twice")
	}

	conn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ask := func(name string) byte {
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		conn.Write(query(9, name))
		buf := make([]byte, 512)
		n, err := conn.Read(buf)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return buf[n-1]
	}
	if got := ask("x.t.example.com"); got != 'A' {
		t.Errorf("x.t.example.com went to %q", got)
	}
	if got := ask("y.deep.t.example.com"); got != 'B' {
		t.Errorf("longest zone not preferred: %q", got)
	}
	if got := ask("other.example.net"); got != 'U' {
		t.Errorf("unknown zone not sent to the fallback: %q", got)
	}

	// TCP shares the address.
	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	q := query(3, "z.t.example.com")
	frame := append([]byte{byte(len(q) >> 8), byte(len(q))}, q...)
	tcp.SetDeadline(time.Now().Add(3 * time.Second))
	tcp.Write(frame)
	header := make([]byte, 2)
	if _, err := io.ReadFull(tcp, header); err != nil {
		t.Fatal(err)
	}
	answer := make([]byte, binary.BigEndian.Uint16(header))
	io.ReadFull(tcp, answer)
	tcp.Close()
	if answer[len(answer)-1] != 'A' {
		t.Errorf("tcp query went to %q", answer[len(answer)-1])
	}

	s2.release(b)
	s1.release(a)
	sharedAccess.Lock()
	_, still := sharedByAddr[addr]
	sharedAccess.Unlock()
	if still {
		t.Fatal("listener kept after the last tunnel left")
	}
}
