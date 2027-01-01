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

package component

// Entry pairs a Component with the registration options configured for it.
type Entry struct {
	Comp Component
	Opts []Option
}

// Registry holds an ordered set of components to be mounted on a Nano node.
type Registry struct {
	entries []Entry
}

// NewRegistry returns an empty component Registry.
func NewRegistry() *Registry {
	return &Registry{}
}

// Register appends c along with its registration options to the registry.
func (r *Registry) Register(c Component, options ...Option) {
	r.entries = append(r.entries, Entry{Comp: c, Opts: options})
}

// List returns all registered components and their options in registration
// order.
func (r *Registry) List() []Entry {
	if r == nil {
		return nil
	}
	return r.entries
}
