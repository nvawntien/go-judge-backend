"""Original synthetic exercises for the local Beyond LeetCode acceptance fixture."""
from dataclasses import dataclass


@dataclass(frozen=True)
class Lesson:
    key: str
    topic: str
    reading: str
    question: str
    options: tuple[str, str, str, str]
    answer: int
    explanation: str
    title: str
    statement: str
    inputs: str
    output: str
    limits: tuple[str, ...]
    examples: tuple[tuple[str, str], ...]
    reference: str

    def solution(self):
        return 'package main\nimport "fmt"\nfunc main() {\n' + self.reference + '\n}\n'


PILOT = (
    Lesson(
        "os-time-slices", "Operating Systems",
        "A scheduler gives one runnable task a time slice of at most q ticks. "
        "If the task still has work at the end of its slice, it returns to the ready queue. "
        "For 10 ticks of work and a quantum of 4, the slices last 4, 4 and 2 ticks. "
        "Count the final partial slice once. An exact multiple needs no extra slice.",
        "A task needs 12 ticks and the quantum is 4. How many slices does it need?",
        ("2", "3", "4", "12"), 2, "Three full slices exhaust the work exactly.",
        "Scheduler Slices",
        "Count all slices used by independent tasks. Every task starts ready and runs until finished. "
        "Each dispatch consumes at most q ticks. Ignore switching cost.",
        "Read n and q followed by n positive service times.", "Print the total number of slices.",
        ("1 <= n <= 100000", "1 <= q, service time <= 1000000000"),
        (("3 4\n10 4 1", "5"), ("1 1\n1", "1"), ("2 5\n5 10", "3"),
         ("3 1\n1000000000 1000000000 1000000000", "3000000000")),
        """var n, q, ticks, total int64
fmt.Scan(&n, &q)
for ; n > 0; n-- {
    fmt.Scan(&ticks)
    total += (ticks-1)/q + 1
}
fmt.Println(total)"""),
    Lesson(
        "network-forwarding", "Networking",
        "A forwarding table can contain several routes to the same destination. "
        "Each route describes a prefix. A packet takes the matching route with the longest prefix. "
        "In this simplified eight-bit network, 10 covers addresses 128 through 191. "
        "The more specific 101 covers only 160 through 191. A length of zero matches every address.",
        "Destination 170 begins with 10101010 in binary. Which of these matching prefixes wins?",
        ("Default", "1", "10", "101"), 4, "The three leading bits match 101, the longest listed prefix.",
        "Eight Bit Router",
        "Choose the first route among those with the longest matching prefix. "
        "A route matches when its first k high bits equal those of the destination.",
        "Read n and destination d, then n pairs of address a and prefix length k.",
        "Print the one-based route index or 0 when no route matches.",
        ("1 <= n <= 100000", "0 <= a, d <= 255", "0 <= k <= 8"),
        (("3 170\n0 0\n128 2\n160 3", "3"), ("1 0\n255 8", "0"),
         ("2 255\n255 8\n255 8", "1"), ("1 0\n255 0", "1"), ("2 127\n128 1\n0 1", "2")),
        """var n, d, a, k, index int
fmt.Scan(&n, &d)
best := -1
for i:=1; i<=n; i++ {
    fmt.Scan(&a, &k)
    if k>best && a>>(8-k)==d>>(8-k) { index,best=i,k }
}
fmt.Println(index)"""),
    Lesson(
        "architecture-cache", "Computer Architecture",
        "A direct-mapped cache assigns each block to just one line. With four lines, "
        "block 6 belongs to line 2 because 6 modulo 4 is 2. Block 10 competes for that same line. "
        "A hit requires the requested block to be present. A miss replaces only the mapped line.",
        "An empty two-line cache reads blocks 0, 2, 0. How many reads hit?",
        ("0", "1", "2", "3"), 1, "Both blocks compete for line zero and each read replaces its predecessor.",
        "Cache Hit Counter",
        "Start with L empty cache lines. A read of block b hits if line b modulo L already holds b. "
        "Otherwise place b in that line. Count hits across all reads.",
        "Read n and L followed by n nonnegative block numbers.", "Print the number of hits.",
        ("1 <= n, L <= 100000", "0 <= b <= 1000000000"),
        (("5 2\n0 1 0 2 0", "1"), ("1 1\n0", "0"), ("4 1\n9 9 9 9", "3"),
         ("6 3\n0 1 2 3 1 2", "2")),
        """var n, lines, b, hits int
fmt.Scan(&n, &lines)
cache:=make(map[int]int)
for ; n>0; n-- {
    fmt.Scan(&b)
    i:=b%lines
    if v,ok:=cache[i]; ok && v==b { hits++ }
    cache[i]=b
}
fmt.Println(hits)"""),
    Lesson(
        "design-reservations", "Low-Level Design",
        "Model a seat as free or held. Reserve changes free to held. Cancel changes held to free. "
        "If a command requests the state already stored, leave it unchanged. "
        "This makes consecutive retries safe and ensures a counter changes only when the state changes.",
        "A free seat receives reserve, reserve, cancel. How many state changes occur?",
        ("0", "1", "2", "3"), 3, "Only the first reservation and the cancellation change state.",
        "Seat State Machine",
        "Every seat starts free. R reserves a seat and C cancels it. Ignore commands that request "
        "the current state. Count state changes and seats held at the end.",
        "Read n followed by n pairs of command (R or C) and positive seat ID.",
        "Print the number of state changes and final held seat count, separated by one space.",
        ("1 <= n <= 100000", "1 <= seat ID <= 1000000000"),
        (("4\nR 1\nR 1\nC 1\nR 2", "3 1"), ("1\nC 9", "0 0"),
         ("3\nR 1\nR 1000000000\nC 2", "2 2"), ("3\nR 2\nC 2\nC 2", "2 0")),
        """var n, seat, changes int
var action string
fmt.Scan(&n)
held:=make(map[int]bool)
for ; n>0; n-- {
    fmt.Scan(&action,&seat)
    if held[seat] != (action=="R") {
        changes++
        if action=="R" { held[seat]=true } else { delete(held,seat) }
    }
}
fmt.Println(changes,len(held))"""),
)
