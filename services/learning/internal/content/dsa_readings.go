package content

const arraysReading = `## Arrays: indexes, scans and ranges

An array stores a fixed number of elements in index order. With fixed-size
values in contiguous storage, the address of element i is the base address plus
i times the element size. That is why indexing is O(1); finding an unknown value
still needs a search. For n elements, valid indexes are 0 through n-1.

In Go, an array's length is part of its type. A slice is a view over a backing
array with a length and capacity. Copying a slice does not copy its elements.
For example, b := a[1:3] shares elements with a: assigning b[0] also changes a[1].
Use an explicit element copy when you need independent storage. Appending may
allocate a new backing array; do not depend on aliases observing an append.

## Worked example: summarize a range

Suppose values = [3, -1, 4, 2]. To sum a half-open range [left, right), visit
left, left+1, ..., right-1. The range [1, 3) contains -1 and 4, so its sum is 3.
A useful scan invariant is: before processing index i, total is the sum of
values[left:i]. Start total at zero and stop when i equals right. This handles
an empty range without a special case. Validate 0 <= left <= right <= n first.

For many range-sum queries, build prefix sums:

    prefix[0] = 0
    prefix[i+1] = prefix[i] + values[i]

Here prefix = [0, 3, 2, 6, 8]. The sum of [left, right) is
prefix[right] - prefix[left]. Building the prefix array costs O(n) time and
O(n) extra space; each later query costs O(1). Updating an element makes later
prefix entries stale. Use a numeric type that can hold the largest possible
sum, not just each individual element.

## Self-check

1. What are the sums of [0, 4), [2, 2), and [2, 4)?
2. If a slice view starts at values[1], which original element does view[1] name?
3. Would prefix sums help if you needed only one range sum?

Check your reasoning: the sums are 8, 0, and 6. The view's index 1 names
values[2]. For one query, a direct scan usually avoids unnecessary extra storage;
prefix sums are useful when repeated queries repay their construction cost.
These questions are reading exercises, not tracked problem or quiz attempts.
`

const hashmapsReading = `## Hash maps: remembering what a scan has seen

A hash map associates a key with a value. A hash function helps choose where a
key might be stored; the implementation still needs to distinguish different
keys that collide. Lookups and updates are typically expected O(1), not a
promise that every individual operation always takes constant time. Capacity,
resizing, collisions and key hashing cost matter.

Choose the stored value to match the question: use membership for "have I seen
this?", a count for "how many times?", or an index for "where was it?". In Go,
value, ok := counts[key] separates a missing entry from an entry whose value is
zero. Initialize a map before inserting into it. Do not use map iteration order
as an ordering rule; retain an ordered slice or sort keys if order matters.

## Worked example: two distinct positions

Given values [4, 1, 4] and target 8, find two different positions whose values
sum to the target. Keep a map from value to an earlier index:

    for each index i and value x, from left to right:
        if target-x is in seen:
            return (seen[target-x], i)
        seen[x] = i
    report no pair

At index 0, the complement 4 is absent, so store 4 -> 0. At index 1, complement
7 is absent, so store 1 -> 1. At index 2, complement 4 is present, giving positions
0 and 2. Checking BEFORE inserting ensures the matched position is earlier than
i. If you insert first, a single 4 could incorrectly match itself for target 8.

The invariant is that seen contains only values from positions before the
current position. The scan takes expected O(n) time and up to O(n) extra space.
If several answers exist, this procedure returns the first ending position it
finds; it does not promise every pair or a globally smallest pair of indexes.
The complement calculation must fit the chosen numeric type.

## Self-check

1. Trace values [5] with target 10. Is there a valid answer?
2. Trace [2, 7, 2] with target 4. Which positions form the pair?
3. If the task were to count duplicates, what would you store instead?

Check your reasoning: one position cannot be used twice, so [5] has no answer.
The two 2s at positions 0 and 2 form the second answer. To count occurrences,
increment a frequency for each value; storing only an index loses multiplicity.
These are untracked reading exercises; they do not mark practice items solved.
`

const twoPointersReading = `## Two pointers: shrinking a search space

Two pointers are useful when each move can safely discard candidates. The
movement rule needs a reason; moving whichever pointer feels convenient is not
an algorithm. Start by stating which candidates remain possible and why a move
cannot remove the last valid answer.

## Worked example: a pair in sorted values

Take the sorted values [1, 2, 4, 6, 9] and target 8. Set left = 0 and right = 4.
Use distinct positions by continuing only while left < right.

    sum = values[left] + values[right]
    if sum == target: return the two positions
    if sum < target: move left one position right
    otherwise: move right one position left

The first sum is 1+9=10. It is too large: every value paired with the current 9
inside the remaining interval is at least 1, so none can produce 8. Discard 9 by
decreasing right. Now 1+6=7 is too small: no remaining partner for the current 1
is larger than 6, so discard 1 by increasing left. Then 2+6=8 succeeds.

The invariant is that any pair not yet ruled out has both positions between
left and right. Each unsuccessful step removes one endpoint, so the scan is
O(n) time with O(1) extra space. This proof depends on sorted order. On unsorted
input, it is invalid. Sorting first costs O(n log n) time in a comparison-based
approach and changes positions; preserve original indexes if the answer needs
them. Duplicates are allowed, but the same position is never used twice.

Two pointers also appear in sliding windows, where the invariant concerns a
contiguous interval. Do not transfer a window rule without checking its
assumptions: for instance, "adding a value cannot decrease the sum" requires
nonnegative values. Negative values can break a sum-based shrinking rule.

## Self-check

1. Trace sorted [1, 3, 5, 7] with target 11. When do the pointers meet?
2. Why can [2, 2] produce target 4, while [2] cannot?
3. What goes wrong with using the sorted-pair movement rule on [6, 1, 2] for 3?

Check your reasoning: the first input has no pair, and the pointers meet at
index 2. Two equal values are fine when they occupy distinct positions. For the
unsorted input, the initial sum 6+2 is too large, but discarding 2 loses the valid
1+2 pair. The sorted-order proof was the missing condition.
`

const binarySearchReading = `## Binary search: finding a boundary

Binary search is a boundary-finding method. Suppose a predicate on indexes is
false for a prefix and true for the remaining suffix. We can find the first
true index without inspecting every index. The monotonic false-to-true shape
is essential; arbitrary true/false patterns do not support this search.

## Worked example: the first value at least a target

For sorted values [1, 3, 3, 8], find the first index with value >= 3. Use the
half-open interval [low, high), starting at [0, n):

    while low < high:
        mid = low + (high-low)/2       // integer division
        if values[mid] >= target:
            high = mid
        else:
            low = mid + 1
    return low

Maintain two facts: every index before low has value < target; every index at
or after high, within the array, has value >= target. Initially these statements
refer to empty regions. Each step reduces the unclassified interval.

With target 3: mid=2 gives 3, so high becomes 2. Then mid=1 also gives 3, so
high becomes 1. Finally mid=0 gives 1, so low becomes 1. The boundary is index 1,
including when equal values occur more than once. The interval gets smaller
on both branches, so the loop terminates in O(log n) steps using O(1) space.
Index access must be efficient for that time bound.

The result can equal n when every element is smaller than the target. To test
exact membership, first check result < n, then compare values[result] with the
target. Never index at n. For an empty array, low and high are both zero, the
loop does not run, and zero is the correct insertion position.

## Self-check

1. Find the boundaries for targets 0, 3, 4, and 9 in [1, 3, 3, 8].
2. Why does the false branch use mid+1 rather than mid?
3. Can the same rule find the first index with value > target?

Check your reasoning: the boundaries are 0, 1, 3, and 4. A false midpoint is
already classified, so excluding it both preserves the invariant and guarantees
progress when only one candidate remains. To find the first value strictly
greater than target, change the predicate to > while keeping the invariant
consistent with that predicate. The reading exercises do not create quiz facts.
`
