package fingerprint

import "syscall"

// A local writer might replace a file with a FIFO between Stat and Open.
// Nonblocking open lets us check the opened type without waiting for a peer.
const nonblockingRead = syscall.O_NONBLOCK
