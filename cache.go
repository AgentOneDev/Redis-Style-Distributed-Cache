// Problem 2: LRU eviction + TTL expiration with a min heap priority queue
package main

import (
	"container/heap"
	"container/list"
	"fmt"
	"sync"
	"time"
)

// An item-based cache entry
type item struct {
	key      string
	value    string
	expireAt time.Time
}

// Min heap priority queue for TTL expiration using earliest expiration with highest priority
type minHeap []*item

func (h minHeap) Len() int           { return len(h) }
func (h minHeap) Less(i, j int) bool { return h[i].expireAt.Before(h[j].expireAt) }
func (h minHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *minHeap) Push(x any)        { *h = append(*h, x.(*item)) }

// Removes stale cache entry from end of the heap & returns it for cleanUp
func (h *minHeap) Pop() any {
	old := *h
	x := old[len(old)-1]
	*h = old[:len(old)-1]
	return x
}

// Node represents one cache server
type Node struct {
	name  string
	mu    sync.Mutex
	data  map[string]*list.Element
	lru   *list.List
	ttl   minHeap
	limit int
}

// NewNode creates a new empty node & starts its background cleanUp
func NewNode(name string, limit int) *Node {
	n := &Node{name: name, data: map[string]*list.Element{}, lru: list.New(), limit: limit}
	go n.cleanUp()
	return n
}

// CacheInsert adds/replaces an item in a node
func (n *Node) CacheInsert(key, value string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	// Key already exists: remove the old entry so the new one replaces it
	if el, ok := n.data[key]; ok {
		n.lru.Remove(el)
		delete(n.data, key)
	}

	// Full cache: remove LRU item
	if n.lru.Len() >= n.limit {
		old := n.lru.Remove(n.lru.Back()).(*item)
		delete(n.data, old.key)
		fmt.Printf("    [%s] LRU evicted %s\n", n.name, old.key)
	}

	// Insert the new entry with TTL to front
	it := &item{key, value, time.Now().Add(maxSearchStaleness)}
	n.data[key] = n.lru.PushFront(it)
	heap.Push(&n.ttl, it)
}

// GetCache returns the value of an item-based cache entry on a cache hit, returns false on cache miss
func (n *Node) GetCache(key string) (string, bool) {
	n.mu.Lock()
	defer n.mu.Unlock()

	el, ok := n.data[key]
	if !ok || time.Now().After(el.Value.(*item).expireAt) {
		return "", false
	}

	n.lru.MoveToFront(el)
	return el.Value.(*item).value, true
}

// cleanUp is responsible for checking cache clean-up
func (n *Node) cleanUp() {
	for range time.Tick(50 * time.Millisecond) {
		n.mu.Lock()

		for n.ttl.Len() > 0 && time.Now().After(n.ttl[0].expireAt) {
			it := heap.Pop(&n.ttl).(*item)

			// Deletes the expired entry if it's still the current entry
			if el, ok := n.data[it.key]; ok && el.Value.(*item) == it {
				n.lru.Remove(el)
				delete(n.data, it.key)
				fmt.Printf("    [%s] TTL expired %s\n", n.name, it.key)
			}
		}

		n.mu.Unlock()
	}
}
