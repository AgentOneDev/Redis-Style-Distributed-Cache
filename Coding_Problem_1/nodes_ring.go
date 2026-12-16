// Problem 1: Consistent hashing with salted SHA-256, randomized quicksort & a binary search algorithm
package main

import (
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync"
	"time"
)

const (
	maxSearchStaleness = 200 * time.Millisecond 
	virtualNodes       = 50                     
	minRotateInterval  = time.Hour             
)

// Generic refusal that doesn't reveal which node or why
var errRefused = errors.New("request refused")

// Represents a salted ring layout
type layout struct {
	salt   []byte
	hashes []uint32
	owner  map[uint32]*Node
}

// newLayout places every node on the ring using the salt, then sorts the positions
func newLayout(salt []byte, nodes []*Node) *layout {
	l := &layout{salt: salt, owner: map[uint32]*Node{}}
	for _, n := range nodes {
		for i := 0; i < virtualNodes; i++ {
			h := l.hash(fmt.Sprintf("%s#%d", n.name, i))
			l.hashes = append(l.hashes, h)
			l.owner[h] = n
		}
	}
	l.hashes = quickSort(l.hashes)
	return l
}

// Returns a ring position
func (l *layout) hash(s string) uint32 {
	sum := sha256.Sum256(append(append([]byte{}, l.salt...), s...))
	return binary.BigEndian.Uint32(sum[:4])
}

// Returns the first node clockwise from the key's hash
func (l *layout) pick(key string) *Node {
	i := binarySearch(l.hashes, l.hash(key))

	// If past the last position: go to the start of the ring
	if i == len(l.hashes) {
		i = 0
	}
	return l.owner[l.hashes[i]]
}

// quickSort sorts using a random pivot
func quickSort(a []uint32) []uint32 {
	if len(a) <= 1 {
		return a
	}
	pivot := a[rand.IntN(len(a))]
	var less, equal, greater []uint32
	for _, x := range a {
		switch {
		case x < pivot:
			less = append(less, x)
		case x == pivot:
			equal = append(equal, x)
		default:
			greater = append(greater, x)
		}
	}
	return append(append(quickSort(less), equal...), quickSort(greater)...)
}

// binarySearch returns the index of the first element >= target
func binarySearch(a []uint32, target uint32) int {
	lo, hi := 0, len(a)
	for lo < hi {
		mid := lo + (hi-lo)/2
		if a[mid] < target {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo
}

// secureBytes returns n secret random bytes
func secureBytes(n int) []byte {
	b := make([]byte, n)
	crand.Read(b)
	return b
}

// nextRotation returns an unpredictable rotation time
func nextRotation() time.Time {
	jitter := time.Duration(binary.BigEndian.Uint64(secureBytes(8)) % uint64(minRotateInterval))
	return time.Now().Add(minRotateInterval + jitter)
}

// userServer pairs a user with a node for the token limit
type userServer struct {
	user string
	node *Node
}

// Ring holds the current & previous layout, rotation schedule, token limit & job queues
type Ring struct {
	nodes      []*Node
	cur, prev  *layout
	lastRotate time.Time
	nextRotate time.Time
	tokenUsed  map[userServer]string
	queue      map[*Node]chan string
	wg         sync.WaitGroup
}

// NewRing adds each node, picks a secret salt & schedules the first rotation
func NewRing(nodes ...*Node) *Ring {
	r := &Ring{queue: map[*Node]chan string{}, tokenUsed: map[userServer]string{}}
	for _, n := range nodes {
		r.AddNode(n)
	}
	r.cur, r.nextRotate = newLayout(secureBytes(16), r.nodes), nextRotation()
	return r
}

// AddNode adds a node & starts its worker goroutine, keeping the salt, so 1/n of keys move
func (r *Ring) AddNode(n *Node) {
	q := make(chan string, 16)
	r.queue[n] = q
	r.wg.Add(1)
	go r.worker(n, q)
	r.nodes = append(r.nodes, n)

	// If ring is already built: rebuild it with the same salt
	if r.cur != nil {
		r.cur = newLayout(r.cur.salt, r.nodes)
	}
}

// RotateSalt rotates e.g. after a suspected leak
func (r *Ring) RotateSalt() bool {
	if time.Since(r.lastRotate) < minRotateInterval {
		return false
	}
	r.prev, r.cur = r.cur, newLayout(secureBytes(16), r.nodes)
	r.lastRotate, r.nextRotate = time.Now(), nextRotation()
	r.tokenUsed = map[userServer]string{}
	return true
}

// fetch here stands in for a database we'd otherwise fetch from if using real user data
func fetch(key string) string { return "value of " + key }

// Get returns a cached value/generic error if denied
func (r *Ring) Get(user, ip, token, resource string) (string, error) {
	// After rotation time passed: rotate the salt
	if time.Now().After(r.nextRotate) {
		r.RotateSalt()
	}
	node := r.cur.pick(token)
	key := token + "/" + resource

	// User already used a different token on particular node: deny
	us := userServer{user, node}
	if used, ok := r.tokenUsed[us]; ok && used != token {
		fmt.Printf("  DENY  %-18s user %s (ip %s) on %s\n", key, user, ip, node.name)
		return "", errRefused
	}
	r.tokenUsed[us] = token

	// Cache hit: return the cached value
	if v, ok := node.GetCache(key); ok {
		fmt.Printf("  HIT   %-18s on %s\n", key, node.name)
		return v, nil
	}

	// After a rotation: copy the entry from its old node instead of refetching
	if r.prev != nil {
		if old := r.prev.pick(token); old != node {
			if v, ok := old.GetCache(key); ok {
				node.CacheInsert(key, v)
				fmt.Printf("  MOVED %-18s %s -> %s\n", key, old.name, node.name)
				return v, nil
			}
		}
	}

	// Cache miss: fetch & cache it
	v := fetch(key)
	node.CacheInsert(key, v)
	fmt.Printf("  MISS  %-18s on %s\n", key, node.name)
	return v, nil
}

// Schedule queues a background refresh of a key on the node that owns its token
func (r *Ring) Schedule(token, resource string) {
	r.queue[r.cur.pick(token)] <- token + "/" + resource
}

// worker refreshes one node's queued keys in order, using its own channel to avoid a data race
func (r *Ring) worker(n *Node, q <-chan string) {
	defer r.wg.Done()
	for key := range q {
		n.CacheInsert(key, fetch(key))
		fmt.Printf("  JOB   %-18s refreshed on %s\n", key, n.name)
	}
}

// Close stops new jobs & waits for queued ones
func (r *Ring) Close() {
	for _, q := range r.queue {
		close(q)
	}
	r.wg.Wait()
}

// Later run simulations using real/standin user data
func main() {}