# Redis-Style Distributed Cache

A small Go program that shows how a distributed in-memory cache such as Redis works, 

Problem 1: Routes each request to the right cache node/server within a ring. 
Algorithms used - randomized quicksort & binary search

Problem 2: Stores cache entries, cache eviction & cache expiration using TTL. 
Algorithms used - doubly linked list (LRU) & min-heap priority queue (TTL)

# Requirements & build

Go 1.24 or newer

go vet .                                                  # checks for mistakes

go build .                                                # compiles the program

`main()` is intentionally empty, so the built program runs and exits without output. To generate output, a simulation using pre-defined data for user searches or fetching from a real database would be defined.


# How a request flows

Get(user, ip, token, resource):
1. Rotation deadline passed? - Rotate the salt
2. Pick the node   - salted hash + binary search on the ring (Problem 1)
3. Token limit     - user already used a different token here? DENY
4. Cache hit       - return the value (Problem 2)
5. Just rotated?   - copy the entry from its old node
6. Cache miss      - fetch, insert (evict LRU) & return(Problem 2)



# Complexity
(n = no. of entries in one node, v = total ring virtual positions (nodes × 50))

1. Build ring (newLayout) - Randomized quicksort at O(v log v)

2. Route a key (pick) - SHA-256 + binary search at O(log v)

3. Look up an entry (GetCache) - Hash map + linked list at O(1)

4. Insert an entry (CacheInsert) - Map + list + heap push at O(log n)

5. Evict LRU  - linked list at O(1)

6. Expire one entry (cleanUp) - Min-heap pop at O(log n)

7. Add a node / rotate salt - building ring with quicksort at O(v log v)


# Key Takeaways

# Problem 1 Takeaway: 
1. Hash function (Placing servers and keys on a ring) - A hash must be predictable for the system (a key always lands on the same server) but should be unpredictable for attackers. A secret random salt does this.
2. Sorted array + binary search	(Finding a key's server in O(log n)) -	Sorting once makes every later lookup cheap, also for fast searches.
3. Randomized quicksort	(Sorting the ring) - Randomness guards against worst-case inputs. Randomness in the pivot is safe, however, since we can change the speed but never the result.
4. Hash table (Mapping ring positions to servers) - Lookups, O(1) lookups specifically, can actually glue tied structures together.
5. Other security lesson - the choice of hash also matters. A simple/plain hash can lets anyone predict where keys land and overload one server. A salted hash, rotated at random times, makes that map a secret and also short-lived since keeping the salt when a server is added - means scaling up can only still move about 1/n of the data, so attackers can't wipe the cache through forcing scale-ups.

# Problem 2 Takeaway:
1. Hash table + doubly linked list (LRU cache with O(1) lookup, update and TTL-based eviction) - Combining the two structures gives a map that can find an item fast and a list to track expiration time.
2. Min-heap (priority queue - expires entries with earliest expiration first) - Only the top of the heap needs checking, so there's never an unnecessary full scan.
3. Lazy deletion (Old heap entries are skipped, not searched for) -	Removing an arbitrary heap item costs O(n). Skipping it later costs nothing extra, can be considered during efficiency.


# Data races x Concurrency Takeaway: 
This is where I found data structures meeting concurrency - Each data structure is correct on its own, but two threads changing the same one at once can corrupt it. For example, a heap can lose its ordering, a linked list can lose a pointer, and a map can as well crash.

Solution:
Each cache node's map, list and heap share one lock, so they will always be updated together and stay consistent with each other's updates.
This can also be fixed by giving each worker its own channel - avoids workers reading a shared map while it's also still being built. 


# Other takeaways
1. Pick the correct data structures for operations needed
2. Efficiency in combining structures to avoid overloading a single structure / for more efficient operations (e.g.map + list, map + heap)
3. Randomness can guard against worst-case inputs (quicksort) and against attackers (salt, rotation timings).


# References
# Go documentation
- [container/heap](https://pkg.go.dev/container/heap) · [container/list](https://pkg.go.dev/container/list)
- [crypto/rand](https://pkg.go.dev/crypto/rand) · [crypto/sha256](https://pkg.go.dev/crypto/sha256) · [encoding/binary](https://pkg.go.dev/encoding/binary)
- [math/rand/v2](https://pkg.go.dev/math/rand/v2) · [sync](https://pkg.go.dev/sync) · [time](https://pkg.go.dev/time)
- [Data race detector](https://go.dev/doc/articles/race_detector)

# Redis documentation
- [Key eviction](https://redis.io/docs/latest/develop/reference/eviction/)
- [Redis scalability: clustering, sharding & hash slots](https://redis.io/tutorials/operate/redis-at-scale/scalability/)
