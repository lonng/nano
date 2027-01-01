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

package cli

import "testing"

func FuzzParseManifest(f *testing.F) {
	f.Add([]byte(`name: demo
module: example.com/demo
mode: unified
serializer: json
nodes:
  - name: app
    role: unified
    cmd: ./
    client_addr: 127.0.0.1:3250
`))
	f.Add([]byte(`name: cluster-app
mode: cluster
nodes:
  - name: seed
    role: seed
    cmd: ./cmd/seed
    service_addr: 127.0.0.1:3456
  - name: edge
    role: edge
    cmd: ./cmd/edge
    depends_on: [seed]
    node_id: 1
    env:
      NANO_ENV: dev
`))
	f.Add([]byte{})
	f.Add([]byte(":::invalid:::\n\t\x00\xff"))

	f.Fuzz(func(_ *testing.T, data []byte) {
		m, err := ParseManifest(data)
		if err != nil {
			return
		}
		_ = m.Validate()
		_ = MarshalManifest(m)
	})
}
