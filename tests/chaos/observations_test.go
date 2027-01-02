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

import (
	"errors"
	"fmt"
)

type eventKind uint8

const (
	elected eventKind = iota + 1
	revoked
	mutation
)

type commit struct {
	revision, epoch uint64
	writer          string
	kind            eventKind
}

// checkAuthority checks the store's linearized history, not a sampling of
// local isLeader flags. Revisions may skip unrelated store transactions.
func checkAuthority(events []commit) error {
	var previous uint64
	var owner commit
	writes := 0
	for _, event := range events {
		if event.revision <= previous || event.writer == "" {
			return fmt.Errorf("invalid event after revision %d: %+v", previous, event)
		}
		previous = event.revision
		switch event.kind {
		case elected:
			if event.epoch != event.revision {
				return fmt.Errorf("epoch is not the creation revision: %+v", event)
			}
			owner = event
		case revoked, mutation:
			if owner.writer != event.writer || owner.epoch != event.epoch {
				return fmt.Errorf("unfenced event %+v; active owner %+v", event, owner)
			}
			if event.kind == revoked {
				owner = commit{}
			} else {
				writes++
			}
		default:
			return fmt.Errorf("unknown event type at revision %d", event.revision)
		}
	}
	if writes == 0 {
		return errors.New("no membership writes observed")
	}
	return nil
}

type member struct {
	id, incarnation, address string
}

// checkMembers compares one surviving peer with an independently observed
// authoritative snapshot at the same revision, not just its member count.
func checkMembers(want, got []member) error {
	if len(want) == 0 || len(got) != len(want) {
		return fmt.Errorf("expected %d members, observed %d", len(want), len(got))
	}
	remaining := make(map[string]member, len(want))
	addresses := make(map[string]bool, len(want))
	for _, m := range want {
		if _, dup := remaining[m.id]; dup || addresses[m.address] || m.id == "" || m.address == "" || m.incarnation == "" {
			return fmt.Errorf("invalid reference membership: %+v", m)
		}
		remaining[m.id] = m
		addresses[m.address] = true
	}
	for _, m := range got {
		if expected, found := remaining[m.id]; !found || m != expected {
			return fmt.Errorf("unexpected or duplicate member %+v; expected %+v", m, expected)
		}
		delete(remaining, m.id)
	}
	return nil
}
