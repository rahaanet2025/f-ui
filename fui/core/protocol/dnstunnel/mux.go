// Package dnstunnel runs DNS-tunnel servers (CottenDNS and Soar) inside
// F-UI's core.
//
// A DNS tunnel answers for its own zone on port 53, and a server has only one
// port 53. Every DNS-tunnel inbound that listens on the same address therefore
// shares one UDP socket and one TCP listener, and each query goes to the
// inbound whose zone it is for. A query for any other zone goes to the
// fallback upstream when one is set, which is how a standalone tunnel server
// (an existing MasterDnsVPN, say) keeps working behind F-UI on a loopback
// port, and is refused otherwise.
package dnstunnel

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/log"
)

// zoneHandler serves the queries of one tunnel zone.
type zoneHandler interface {
	// handleUDP serves one UDP query. It may answer later, through reply.
	handleUDP(query []byte, from *net.UDPAddr, reply func([]byte))
	// handleTCP serves one query read from a TCP stream and returns the
	// answer, or nil to send none.
	handleTCP(query []byte) []byte
}

const (
	maxInFlight      = 4096
	upstreamTimeout  = 6 * time.Second
	tcpIdleTimeout   = 60 * time.Second
	maxTCPConnsPerIP = 64
)

type shared struct {
	key      string
	logger   log.ContextLogger
	udp      *net.UDPConn
	tcp      net.Listener
	access   sync.RWMutex
	zones    map[string]zoneHandler
	fallback map[zoneHandler]string
	refs     int
	inflight chan struct{}
	closed   chan struct{}
	tcpPerIP sync.Map
}

var (
	sharedAccess sync.Mutex
	sharedByAddr = map[string]*shared{}
)

// acquire registers zones for h on the listener at addr, opening it if this is
// the first tunnel on that address.
func acquire(addr string, zones []string, h zoneHandler, fallback string, logger log.ContextLogger) (*shared, error) {
	sharedAccess.Lock()
	defer sharedAccess.Unlock()
	s := sharedByAddr[addr]
	if s == nil {
		udpAddr, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			return nil, err
		}
		udp, err := net.ListenUDP("udp", udpAddr)
		if err != nil {
			return nil, err
		}
		_ = udp.SetReadBuffer(4 << 20)
		_ = udp.SetWriteBuffer(4 << 20)
		tcp, err := net.Listen("tcp", addr)
		if err != nil {
			udp.Close()
			return nil, err
		}
		s = &shared{
			key:      addr,
			logger:   logger,
			udp:      udp,
			tcp:      tcp,
			zones:    map[string]zoneHandler{},
			fallback: map[zoneHandler]string{},
			inflight: make(chan struct{}, maxInFlight),
			closed:   make(chan struct{}),
		}
		sharedByAddr[addr] = s
		go s.serveUDP()
		go s.serveTCP()
	}
	s.access.Lock()
	defer s.access.Unlock()
	for _, zone := range zones {
		if owner, taken := s.zones[zone]; taken && owner != h {
			for _, z := range zones {
				if s.zones[z] == h {
					delete(s.zones, z)
				}
			}
			if s.refs == 0 {
				s.shutdownLocked()
			}
			return nil, errors.New("another DNS-tunnel inbound already serves " + zone)
		}
		s.zones[zone] = h
	}
	if fallback != "" {
		s.fallback[h] = fallback
	}
	s.refs++
	return s, nil
}

// release removes h's zones and closes the listener once no tunnel uses it.
func (s *shared) release(h zoneHandler) {
	sharedAccess.Lock()
	defer sharedAccess.Unlock()
	s.access.Lock()
	defer s.access.Unlock()
	for zone, owner := range s.zones {
		if owner == h {
			delete(s.zones, zone)
		}
	}
	delete(s.fallback, h)
	s.refs--
	if s.refs <= 0 {
		s.shutdownLocked()
	}
}

func (s *shared) shutdownLocked() {
	select {
	case <-s.closed:
		return
	default:
	}
	close(s.closed)
	s.udp.Close()
	s.tcp.Close()
	if sharedByAddr[s.key] == s {
		delete(sharedByAddr, s.key)
	}
}

// route finds the handler for a query, or the fallback upstream.
func (s *shared) route(query []byte) (zoneHandler, string) {
	name, ok := questionName(query)
	if !ok {
		return nil, ""
	}
	s.access.RLock()
	defer s.access.RUnlock()
	// Longest matching zone first: a.b.example.com before example.com.
	for candidate := name; ; {
		if h, found := s.zones[candidate]; found {
			return h, ""
		}
		dot := strings.IndexByte(candidate, '.')
		if dot < 0 {
			break
		}
		candidate = candidate[dot+1:]
	}
	for _, upstream := range s.fallback {
		return nil, upstream
	}
	return nil, ""
}

func (s *shared) serveUDP() {
	buffer := make([]byte, 65535)
	for {
		n, from, err := s.udp.ReadFromUDP(buffer)
		if err != nil {
			select {
			case <-s.closed:
				return
			default:
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			s.logger.Debug("dns tunnel: udp read: ", err)
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if n < 12 {
			continue
		}
		query := append([]byte(nil), buffer[:n]...)
		select {
		case s.inflight <- struct{}{}:
		default:
			continue // overloaded: drop, the resolver retries
		}
		go func() {
			defer func() { <-s.inflight }()
			reply := func(answer []byte) {
				if len(answer) > 0 {
					_, _ = s.udp.WriteToUDP(answer, from)
				}
			}
			h, upstream := s.route(query)
			switch {
			case h != nil:
				h.handleUDP(query, from, reply)
			case upstream != "":
				reply(exchangeUDP(upstream, query))
			default:
				reply(refused(query))
			}
		}()
	}
}

func (s *shared) serveTCP() {
	for {
		conn, err := s.tcp.Accept()
		if err != nil {
			select {
			case <-s.closed:
				return
			default:
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go s.serveTCPConn(conn)
	}
}

func (s *shared) serveTCPConn(conn net.Conn) {
	defer conn.Close()
	host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	counter, _ := s.tcpPerIP.LoadOrStore(host, new(int32Counter))
	c := counter.(*int32Counter)
	if c.add(1) > maxTCPConnsPerIP {
		c.add(-1)
		return
	}
	defer c.add(-1)
	header := make([]byte, 2)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(tcpIdleTimeout))
		if _, err := io.ReadFull(conn, header); err != nil {
			return
		}
		size := int(binary.BigEndian.Uint16(header))
		if size < 12 {
			return
		}
		query := make([]byte, size)
		if _, err := io.ReadFull(conn, query); err != nil {
			return
		}
		var answer []byte
		h, upstream := s.route(query)
		switch {
		case h != nil:
			answer = h.handleTCP(query)
		case upstream != "":
			answer = exchangeUDP(upstream, query)
		default:
			answer = refused(query)
		}
		if len(answer) == 0 || len(answer) > 65535 {
			continue
		}
		out := make([]byte, 2+len(answer))
		binary.BigEndian.PutUint16(out, uint16(len(answer)))
		copy(out[2:], answer)
		_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
		if _, err := conn.Write(out); err != nil {
			return
		}
	}
}

type int32Counter struct {
	access sync.Mutex
	n      int32
}

func (c *int32Counter) add(delta int32) int32 {
	c.access.Lock()
	defer c.access.Unlock()
	c.n += delta
	return c.n
}

// exchangeUDP forwards one query to a plain DNS server over UDP.
func exchangeUDP(upstream string, query []byte) []byte {
	conn, err := net.DialTimeout("udp", upstream, upstreamTimeout)
	if err != nil {
		return nil
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(upstreamTimeout))
	if _, err := conn.Write(query); err != nil {
		return nil
	}
	answer := make([]byte, 65535)
	for {
		n, err := conn.Read(answer)
		if err != nil {
			return nil
		}
		// Only the answer to this query: same ID.
		if n >= 12 && answer[0] == query[0] && answer[1] == query[1] {
			return answer[:n]
		}
	}
}

// questionName reads the first question's name, lower case, without the
// final dot.
func questionName(msg []byte) (string, bool) {
	if len(msg) < 12 || binary.BigEndian.Uint16(msg[4:6]) == 0 {
		return "", false
	}
	var labels []string
	offset := 12
	for jumps := 0; ; {
		if offset >= len(msg) {
			return "", false
		}
		length := int(msg[offset])
		switch {
		case length == 0:
			return strings.ToLower(strings.Join(labels, ".")), true
		case length&0xC0 == 0xC0:
			if offset+1 >= len(msg) || jumps > 8 {
				return "", false
			}
			offset = int(binary.BigEndian.Uint16(msg[offset:offset+2]) & 0x3FFF)
			jumps++
		case length > 63:
			return "", false
		default:
			if offset+1+length > len(msg) {
				return "", false
			}
			labels = append(labels, string(msg[offset+1:offset+1+length]))
			offset += 1 + length
		}
	}
}

// refused answers a query this server has no zone for with REFUSED.
func refused(query []byte) []byte {
	if len(query) < 12 {
		return nil
	}
	end, ok := questionEnd(query)
	if !ok {
		end = 12
	}
	answer := append([]byte(nil), query[:end]...)
	answer[2] = 0x80 | (query[2] & 0x79) // QR, keep opcode and RD
	answer[3] = 5                        // REFUSED
	if end == 12 {
		binary.BigEndian.PutUint16(answer[4:6], 0)
	} else {
		binary.BigEndian.PutUint16(answer[4:6], 1)
	}
	binary.BigEndian.PutUint16(answer[6:8], 0)
	binary.BigEndian.PutUint16(answer[8:10], 0)
	binary.BigEndian.PutUint16(answer[10:12], 0)
	return answer
}

// questionEnd returns where the first question ends.
func questionEnd(msg []byte) (int, bool) {
	if binary.BigEndian.Uint16(msg[4:6]) == 0 {
		return 0, false
	}
	offset := 12
	for {
		if offset >= len(msg) {
			return 0, false
		}
		length := int(msg[offset])
		if length == 0 {
			offset++
			break
		}
		if length&0xC0 == 0xC0 {
			offset += 2
			break
		}
		offset += 1 + length
	}
	offset += 4 // QTYPE and QCLASS
	if offset > len(msg) {
		return 0, false
	}
	return offset, true
}

// normalizeZone lower-cases a zone and drops dots at either end.
func normalizeZone(zone string) string {
	return strings.Trim(strings.ToLower(strings.TrimSpace(zone)), ".")
}
