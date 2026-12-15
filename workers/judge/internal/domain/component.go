package domain

import "go-judge-system/pkg/judge"

// ComposeOfficial is used only for the metadata returned by Problem. The
// sandbox receives the driver but persisted submissions retain user code only.
func ComposeOfficial(mode string, restricted bool, language, source string) (string, error) {
	if err := judge.ValidateComponent(mode, restricted, language, source); err != nil {
		return "", MarkNonRetryable(err)
	}
	if mode == "" {
		return source, nil
	}
	return queueDriver + source, nil
}

// Each process starts with an empty queue. Inputs never pop an empty queue.
const queueDriver = `#include <cstdio>
void queue_push(int value);
int queue_pop();
int main() {
    int count;
    if (std::scanf("%d", &count) != 1 || count < 0 || count > 100000) return 1;
    int size = 0;
    for (int i = 0; i < count; ++i) {
        int op, value;
        if (std::scanf("%d", &op) != 1) return 1;
        if (op == 1) {
            if (std::scanf("%d", &value) != 1) return 1;
            queue_push(value);
            ++size;
        } else if (op == 2 && size > 0) {
            std::printf("%d\n", queue_pop());
            --size;
        } else return 1;
    }
    return 0;
}
#line 1 "component.cpp"
`
