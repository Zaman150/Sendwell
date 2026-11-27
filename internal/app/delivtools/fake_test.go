package delivtools

import (
	"context"
	"net"
	"strings"
	"sync"
)

// fakeResolver answers from maps; a missing name is NXDOMAIN.
type fakeResolver struct {
	mu      sync.Mutex
	txt     map[string][]string
	mx      map[string][]*net.MX
	ip      map[string][]net.IP
	fail    map[string]bool
	queried []string
}

func newFake() *fakeResolver {
	return &fakeResolver{txt: map[string][]string{}, mx: map[string][]*net.MX{}, ip: map[string][]net.IP{}, fail: map[string]bool{}}
}

func nx(name string) error { return &net.DNSError{Err: "no such host", Name: name, IsNotFound: true} }

func (f *fakeResolver) note(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queried = append(f.queried, name)
	return f.fail[name]
}

func (f *fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	name = strings.TrimSuffix(name, ".")
	if f.note(name) {
		return nil, &net.DNSError{Err: "timeout", Name: name, IsTimeout: true}
	}
	if v, ok := f.txt[name]; ok {
		return v, nil
	}
	return nil, nx(name)
}

func (f *fakeResolver) LookupMX(_ context.Context, name string) ([]*net.MX, error) {
	name = strings.TrimSuffix(name, ".")
	if f.note(name) {
		return nil, &net.DNSError{Err: "timeout", Name: name, IsTimeout: true}
	}
	if v, ok := f.mx[name]; ok {
		return v, nil
	}
	return nil, nx(name)
}

func (f *fakeResolver) LookupIP(_ context.Context, _ string, host string) ([]net.IP, error) {
	host = strings.TrimSuffix(host, ".")
	if f.note(host) {
		return nil, &net.DNSError{Err: "timeout", Name: host, IsTimeout: true}
	}
	if v, ok := f.ip[host]; ok {
		return v, nil
	}
	return nil, nx(host)
}

func (f *fakeResolver) asked(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, q := range f.queried {
		if q == name {
			return true
		}
	}
	return false
}

func testService(r Resolver, lists []Blocklist) *Service {
	s := New(Options{Resolver: r, Blocklists: lists})
	s.discoverDKIM = nil
	return s
}

func hasFinding(fs []Finding, severity, titlePart string) bool {
	for _, f := range fs {
		if f.Severity == severity && strings.Contains(f.Title, titlePart) {
			return true
		}
	}
	return false
}
