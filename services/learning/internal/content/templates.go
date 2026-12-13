// Package content provides original, unpublished staff authoring templates.
// It performs no persistence, automatic seeding, publication or learner reads.
package content

import (
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application"
	"go-judge-system/services/learning/internal/domain"
)

// Templates returns detached definitions in stable display order. All mutable
// slices are newly allocated per call; editing one draft cannot change another.
// Callers must authorize staff before exposing bodies and use the application
// authoring path to persist a draft. Empty Practice is deliberate: these are
// reading-only until content owners supply real problem/quiz references.
func Templates() []application.Definition {
	return []application.Definition{
		{
			ID: "dsa-foundations", Title: "DSA foundations", Track: contenttrack.DSA, Published: false,
			Nodes: []domain.Node{
				{ID: "arrays", Title: "Arrays: indexes, scans and ranges", Reading: arraysReading},
				{ID: "hashmaps", Title: "Hash maps: remembering what a scan has seen", Prerequisites: []string{"arrays"}, Reading: hashmapsReading},
				{ID: "two-pointers", Title: "Two pointers: shrinking a search space", Prerequisites: []string{"arrays"}, Reading: twoPointersReading},
				{ID: "binary-search", Title: "Binary search: finding a boundary", Prerequisites: []string{"arrays"}, Reading: binarySearchReading},
			},
		},
		{
			ID: "os-basics", Title: "OS basics", Track: contenttrack.BeyondLeetcode, Published: false,
			Nodes: []domain.Node{
				{ID: "processes-and-threads", Title: "Processes and threads: isolation and execution", Reading: processesReading},
				{ID: "virtual-memory", Title: "Virtual memory: addresses, pages and faults", Prerequisites: []string{"processes-and-threads"}, Reading: virtualMemoryReading},
				{ID: "synchronization", Title: "Synchronization: protecting shared state", Prerequisites: []string{"processes-and-threads", "virtual-memory"}, Reading: synchronizationReading},
			},
		},
		{
			ID: "data-structures", Title: "Data structures by example", Track: contenttrack.DSA,
			Nodes: []domain.Node{
				{ID: "arrays-strings", Title: "Arrays and Strings", Reading: `A word game asks whether LEVEL reads the same backwards. Store the five ASCII letters in order and start with indexes 0 and 4. Both hold L. Move inward to indexes 1 and 3. Both hold E. The pointers meet at V, so every pair matched.

For a sequence of length n, compare index i with n − 1 − i. Stop at the first mismatch or when the pointers meet or cross. This takes at most floor(n/2) comparisons and constant extra space. For general Unicode text, first decide what counts as one character. A byte offset may split a character.

**Try it.** Which comparison rejects LEVER? The first pair, L and R, already differs.`},
				{ID: "linked-lists", Title: "Linked Lists", Prerequisites: []string{"arrays-strings"}, Reading: `A playlist starts A → C → D. Each song stores the link to its successor. To insert B after A, first set B.next to A.next. Then set A.next to B. Walk from the head to check the result: A → B → C → D.

The order matters. If you overwrite A.next first and then copy it into B.next, B points to itself. Saving the old successor preserves the rest of the list.

**Try it.** How do you remove C when you already hold B? Assign B.next = B.next.next. Changing the link takes constant time. Finding B from the head can take a linear scan.`},
				{ID: "stack-queue", Title: "Stack and Queue", Prerequisites: []string{"arrays-strings"}, Reading: `An editor remembers edits on a stack. Push A, B and C. Undo pops C first because the most recent edit is on top. A printer keeps jobs in a queue. Enqueue the same three jobs and the first removal returns A.

A stack adds and removes at the same end. A queue adds at the back and removes at the front. A circular array can advance a queue's front index without shifting every remaining item.

**Try it.** After one removal, add D. The next stack pop returns D. The next queue removal returns B because B has waited longest.`},
				{ID: "trees", Title: "Trees", Prerequisites: []string{"linked-lists", "stack-queue"}, Reading: `A folder A links to children B and C. B links to D and E. C has no children. Each link goes from a parent to a child, and every folder except the root has one parent.

To visit by level, start a queue with A. Remove A and append B and C. Remove B and append D and E. The queue now contains C, D, E. The full visit order is A, B, C, D, E.

**Try it.** How can a stack visit the left subtree first? Push the right child before the left child at each step. Popping the stack then visits A, B, D, E, C. Each traversal visits every folder once.`},
			},
		},
	}
}
