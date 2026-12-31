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

// Base provides default no-op implementations of the Component lifecycle hooks.
// Embed Base in custom service structs and override only the hooks you need.
type Base struct{}

// Init is called during node startup before AfterInit.
func (c *Base) Init() {}

// AfterInit is called during node startup after all components have run Init.
func (c *Base) AfterInit() {}

// BeforeShutdown is called during node shutdown in reverse registration order
// before Shutdown.
func (c *Base) BeforeShutdown() {}

// Shutdown is called during node shutdown in reverse registration order after
// all components have run BeforeShutdown.
func (c *Base) Shutdown() {}
