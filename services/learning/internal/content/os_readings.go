package content

const processesReading = `## Processes and threads: isolation and execution

An operating system manages access to CPU time, memory and devices. A process
is an execution environment with resources such as a virtual address space and
open handles. A thread is an execution path with its own instruction position,
register state and stack. Threads in one process usually share its address
space, so they can exchange data cheaply but can also corrupt shared state.
Different processes normally have separate address spaces; deliberate shared
memory and other inter-process communication mechanisms are exceptions.

## Worked example: a responsive document editor

Imagine an editor that accepts typing while saving a document. One thread can
handle input while another performs a blocking file operation. The scheduler
can run another runnable thread while a thread waits for I/O. On a single CPU
core, this produces interleaved progress, not simultaneous execution of two
instructions from those threads. Multiple cores can execute threads in parallel.
Concurrency describes overlapping progress; parallelism describes simultaneous
execution. A program can be concurrent without being parallel.

The shared document buffer creates a new question: which version is being
saved? If typing changes that buffer during a save, the output might combine
incompatible parts. The program must coordinate access, for example by taking
a consistent copy under a lock and then saving the copy. Simply adding a thread
does not make the operation safe or automatically faster.

A runnable thread is eligible for CPU time; a blocked thread is waiting for a
condition such as I/O or a lock. The scheduler chooses among runnable work.
Switching execution requires preserving and restoring state, so extremely small
tasks can spend a noticeable fraction of time on scheduling and coordination.
Exact states and costs vary by operating system. A language runtime may also
schedule its own tasks over OS threads: a Go goroutine is not a promise of one
dedicated OS thread.

## Self-check

1. Can two threads in one process independently update the same heap object?
2. If a thread blocks on a file read, must every other thread stop running?
3. Would putting two workers on one core guarantee twice the throughput?

Check your reasoning: both threads can address the shared object, so updates
need coordination. Blocking one thread does not inherently block all other
runnable threads. One core still has finite CPU capacity; concurrency may hide
waiting, but coordination and scheduling add costs. These questions are reading
self-checks, not live quizzes or evidence of solved practice.
`

const virtualMemoryReading = `## Virtual memory: addresses, pages and faults

A program normally uses virtual addresses. The CPU's memory-management hardware
and the operating system translate those addresses to physical memory according
to the current address space. This lets separate processes use the same numeric
virtual address for different storage and lets mappings carry permissions such
as readable, writable or executable. Virtual addresses are not direct claims on
an equally sized amount of physical RAM.

Address spaces are commonly divided into pages. A page table describes mappings
and permissions. A translation cache, often called the TLB, avoids repeating
all translation work on every access. A missing TLB entry is not itself a page
fault: the system may find a valid mapping in the page tables without bringing
any data from disk. Details of the translation walk depend on the architecture.

## Worked example: split an address

Assume a toy machine with 4 KiB pages, or 4096 bytes per page. Virtual address
12345 has page number 3 and offset 57 because 3*4096+57=12345. If virtual page 3
maps to physical frame 10, the translated address is 10*4096+57=41017. The offset
is unchanged. Another process's page 3 might map somewhere else or be unmapped.
The example's page size and mapping are illustrative, not platform guarantees.

A page fault means the requested access cannot complete through the current
mapping as it stands. It may be recoverable: the OS can allocate a zero-filled
page on demand, load file-backed data, or handle a copy-on-write mapping. Some
faults represent invalid addresses or forbidden access and lead to an error
rather than a new mapping. A fault therefore does not always mean disk I/O, and
more virtual memory does not mean more physical capacity.

Copy-on-write lets mappings initially share physical storage while ensuring a
later write gets the required private copy. Shared read-only pages can save RAM;
copying becomes necessary when an allowed write would otherwise change another
private view. Heavy memory pressure can still cause severe performance loss.

## Self-check

1. With 4096-byte pages, what page and offset contain address 8192?
2. If two processes print the same pointer value, do they necessarily share data?
3. Does every page fault require reading a disk?

Check your reasoning: 8192 is page 2, offset 0. Equal virtual addresses in
different address spaces do not prove sharing. A newly allocated zero-filled
page or a copy-on-write fault can be handled without reading file data. These
are untracked reading exercises; real problem/quiz links are still pending.
`

const synchronizationReading = `## Synchronization: protecting shared state

Threads that share an address space also share the risk of inconsistent updates.
Suppose a counter starts at zero and two threads each run "read, add one, write".
Thread A can read 0, thread B can read 0, and both can write 1. Two increments
occurred, but the final result is 1. This interleaving is a useful model of a lost
update; unsynchronized conflicting accesses in a language can also violate its
memory-model rules, so the model is not permission to rely on any observed result.

## Worked example: reserve the last available slot

Suppose available = 1 and each worker performs:

    if available > 0:
        available = available - 1
        report reservation accepted

Without coordination, both workers can observe a positive count and both accept.
Protect the entire check-and-update with the SAME mutex:

    lock mutex
    if available > 0:
        available = available - 1
        accepted = true
    else:
        accepted = false
    unlock mutex
    return accepted

The invariant is that accepted reservations consume distinct available slots
and the count never becomes negative. Protecting only the assignment is too
late: the decision was based on an unprotected read. Every participant that
reads or changes this shared state must follow the same synchronization rule.
A mutex provides mutual exclusion, and its lock/unlock operations also establish
the visibility guarantees defined by the language and synchronization primitive.
An atomic operation can suit a single counter, but separate atomic reads and
writes do not automatically make a multi-step decision atomic.

## Avoid turning coordination into a new problem

Keep critical sections small and release locks on every exit path. Avoid waiting
for slow I/O while holding a lock when the invariant allows you to copy the needed
state and release it. Two threads can deadlock if each holds one lock and waits
for the other's. A consistent lock acquisition order is one way to prevent that
cycle. A condition variable is used with a protected predicate: wait in a loop
and recheck the predicate after waking, because a wake-up does not guarantee the
condition still holds when the waiter gets the lock.

## Self-check

1. Why is "check under a lock, unlock, then decrement" still unsafe?
2. Two operations need locks A and B. What changes if every operation acquires A
   before B instead of allowing either order?
3. Is an in-process mutex enough to coordinate two separate service processes?

Check your reasoning: releasing the lock splits the decision from its update.
A common order prevents the A-then-B versus B-then-A waiting cycle, provided all
participants follow it. A normal in-process mutex is not shared across processes;
use an appropriate shared authority or inter-process mechanism. These reading
self-checks do not publish solved facts or replace future tracked practice.
`
