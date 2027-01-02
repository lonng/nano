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

package chaos

import "testing"

func TestAuthorityNegativeControls(t *testing.T) {
	// Only store-committed events belong in this history, never client reply
	// times. An epoch starts at the leader record's creation revision.
	good := []commit{
		{10, 10, "a", elected},
		{11, 10, "a", mutation},
		{12, 10, "a", revoked},
		{15, 15, "b", elected},
		{18, 15, "b", mutation},
	}
	if err := checkAuthority(good); err != nil {
		t.Fatal(err)
	}
	for name, history := range map[string][]commit{
		"no observations":             nil,
		"no writes":                   good[:1],
		"write before election":       good[1:2],
		"two writers in one epoch":    {good[0], good[1], {12, 10, "b", mutation}},
		"write without lease":         {good[0], good[1], good[2], {13, 10, "a", mutation}},
		"stale leader after election": {good[0], good[1], good[3], {17, 10, "a", mutation}},
		"reused term":                 {good[0], good[2], {15, 10, "b", elected}, good[4]},
		"out of order observation":    {good[0], good[1], good[1]},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkAuthority(history); err == nil {
				t.Fatal("accepted invalid authority history")
			}
		})
	}
}

func TestMembershipNegativeControls(t *testing.T) {
	edge := member{"edge", "v1", "127.0.0.1:25100"}
	room := member{"room", "v2", "127.0.0.1:25101"}
	want := []member{edge, room}
	if err := checkMembers(want, []member{room, edge}); err != nil {
		t.Fatal(err)
	}
	for name, got := range map[string][]member{
		"empty":             nil,
		"missing":           {edge},
		"duplicate":         {edge, edge},
		"stale incarnation": {edge, {"room", "v1", room.address}},
		"ghost":             {edge, room, {"old", "v1", "127.0.0.1:25102"}},
		"wrong route":       {edge, {"room", "v2", edge.address}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := checkMembers(want, got); err == nil {
				t.Fatal("accepted stale membership")
			}
		})
	}
}
