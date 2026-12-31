// Copyright (c) nano Authors. All Rights Reserved.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in all
// copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
// SOFTWARE.

package session

import "sync"

// Router caches sticky remote service-to-member address bindings for a Session.
type Router struct {
	routes sync.Map
}

func newRouter() *Router {
	return &Router{}
}

// Bind associates service with a remote cluster member address.
func (r *Router) Bind(service, address string) {
	r.routes.Store(service, address)
}

// Delete removes any cached member binding for service so that subsequent
// requests select a fresh target (for example, after a backend node restarts
// or when re-matching a session to another server).
func (r *Router) Delete(service string) {
	r.routes.Delete(service)
}

// Find returns the member address currently bound to service and reports
// whether a binding was found.
func (r *Router) Find(service string) (string, bool) {
	v, found := r.routes.Load(service)
	if !found {
		return "", false
	}
	return v.(string), true
}

// DeleteAddress removes every service binding currently pointing to address.
// It is used to invalidate stale sticky routes when a cluster member leaves.
func (r *Router) DeleteAddress(address string) {
	r.routes.Range(func(key, value any) bool {
		if addr, ok := value.(string); ok && addr == address {
			r.routes.Delete(key)
		}
		return true
	})
}

// Addresses returns a deduplicated slice of all remote member addresses
// currently bound in this router.
func (r *Router) Addresses() []string {
	seen := make(map[string]struct{})
	var addrs []string
	r.routes.Range(func(_, value any) bool {
		if addr, ok := value.(string); ok && addr != "" {
			if _, exists := seen[addr]; !exists {
				seen[addr] = struct{}{}
				addrs = append(addrs, addr)
			}
		}
		return true
	})
	return addrs
}
