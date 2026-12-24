package githubtest

import (
	"net/http"
	"slices"
	"sync"
	"testing"
)

// Saboteur は、指定した要求に限って、内側の handler に届く前に応答を差し替える。
type Saboteur struct {
	t    testing.TB
	next http.Handler

	mu            sync.Mutex
	substitutions []substitution
}

type substitution struct {
	method  string
	path    string
	respond http.Handler
}

// NewSaboteur は、差し替えを一つも持たず、どの要求も next に渡す Saboteur を返す。
func NewSaboteur(t testing.TB, next http.Handler) *Saboteur {
	s := &Saboteur{t: t, next: next}
	t.Cleanup(s.reportUnused)
	return s
}

// Fail は、次に届く method と path の要求に、内側の handler へ届けずに、本文のない status の応答を返させる。
func (s *Saboteur) Fail(method, path string, status int) {
	s.substitute(method, path, Response{Status: status})
}

// AcceptRepositoryUpdateWithoutEffect は、次に届く owner/name のリポジトリの更新要求に、内側の handler へ届けずに成功の応答を返させる。
func (s *Saboteur) AcceptRepositoryUpdateWithoutEffect(owner, name string) {
	s.substitute(http.MethodPatch, "/repos/"+owner+"/"+name, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		read := r.Clone(r.Context())
		read.Method = http.MethodGet
		read.Body = http.NoBody
		s.next.ServeHTTP(w, read)
	}))
}

// ServeHTTP は、差し替えに合う要求にはその応答を返し、ほかの要求は内側の handler に渡す。
func (s *Saboteur) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.take(r).ServeHTTP(w, r)
}

func (s *Saboteur) substitute(method, path string, respond http.Handler) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.substitutions = append(s.substitutions, substitution{method: method, path: path, respond: respond})
}

func (s *Saboteur) take(r *http.Request) http.Handler {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, sub := range s.substitutions {
		if sub.method == r.Method && sub.path == r.URL.Path {
			s.substitutions = slices.Delete(s.substitutions, i, i+1)
			return sub.respond
		}
	}
	return s.next
}

func (s *Saboteur) reportUnused() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sub := range s.substitutions {
		s.t.Errorf("substitution for %s %s was not used, want the request to be sent", sub.method, sub.path)
	}
}
