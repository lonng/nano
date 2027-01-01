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

// Package session manages client session state, user ID bindings, request
// contexts, sticky cluster routing, Snowflake session IDs, and lifecycle hooks.
//
// # Immutable Request Contexts
//
// Every incoming request receives a context created via [WithRequestContext]
// carrying the [*Session], immutable message ID ([MIDFromContext]), route
// ([RouteFromContext]), and active [scheduler.Scheduler]. Business handlers
// either return (*Resp, error) directly or call [Session.Respond] with ctx;
// double replies return [ErrReplyAlreadySent] and Notify contexts return
// [ErrNoRequestMID].
//
// # Lifecycle & Concurrency Safety
//
// [Session] methods are concurrency-safe: the key-value store is protected by
// an internal RWMutex, UID and dirty-sync flags use atomic operations, and
// [Session.Context] is automatically canceled when [Session.Close],
// [Session.Kick], or [Lifetime].Close runs. On Domain nodes, mutating UID or
// key-value state marks the session dirty so cluster dispatch calls
// [Session.SyncIfDirty] automatically after the handler returns.
//
// [Connections] generates globally unique Snowflake session IDs (configured
// per Edge node via [ResetNodeID]) and tracks live local connections.
package session
