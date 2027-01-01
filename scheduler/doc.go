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

// Package scheduler provides Nano's serial execution lanes, keyed entity
// queues, typed lock-free actors, generic async results, and periodic timers.
//
// # Execution Tiers
//
// All execution domains implement [Scheduler] (and serial lanes implement
// [IdentifiedScheduler] for same-lane re-entrancy detection):
//   - [Global]: Nano's restartable default single-goroutine main logic loop
//     driven by [Run] and stopped by [Close].
//   - [Lane]: a dedicated, panic-safe, FIFO single-goroutine execution lane
//     with lane-bound [Lane.After] and [Lane.Every] timers.
//   - [KeyedQueue]: dynamic per-key FIFO serial lanes so distinct entities
//     (players, rooms, guilds) scale across cores while each key stays serial.
//   - [Concurrent]: runs each task in its own panic-recovered goroutine.
//
// # Lock-Free State & Typed Async
//
//   - [Actor]: binds per-key entity state S strictly to its [KeyedQueue] lane
//     so callers access S via [Do], [Actor.Exec], [Actor.Post], [Actor.After],
//     and [Actor.Every] without manual mutexes.
//   - [Result]: typed future returned by [Async] supporting straight-line
//     [Result.Await] and same-lane non-blocking continuations via [Result.Then]
//     and [ThenMap].
//
// # Timers
//
// [After], [Every], [Repeat], and [ScheduleCondition] create timers driven by
// the global scheduler loop at [TimerPrecision] resolution. Use [Lane.After],
// [Lane.Every], [KeyedQueue.After], or [Actor.Every] to ensure timer callbacks
// execute directly on the owning serial lane.
package scheduler
