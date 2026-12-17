package base_test

import (
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"sync"
	"testing"
)

func TestPartitionFrontier(t *testing.T) {
	f := base.NewFrontier(7, 3)
	for _, o := range []int64{10, 14, 19} {
		if e := f.Observe(7, o); e != nil {
			t.Fatal(e)
		}
	}
	_ = f.Durable(7, 19)
	acked := int64(-1)
	_ = f.Acknowledge(7, func(n int64) { acked = n })
	if acked != -1 {
		t.Fatal("later complete acknowledged unresolved prefix")
	}
	_ = f.Durable(7, 10)
	_ = f.Acknowledge(7, func(n int64) { acked = n })
	if acked != 11 {
		t.Fatal("numeric gaps treated as observed")
	}
	_ = f.Durable(7, 14)
	_ = f.Acknowledge(7, func(n int64) { acked = n })
	if acked != 20 {
		t.Fatal("durable prefix")
	}
	f.Revoke(7)
	if f.Durable(7, 19) == nil || f.Observe(7, 20) == nil || f.Acknowledge(7, func(int64) { t.Fatal("stale mark") }) == nil {
		t.Fatal("rebalance fence")
	}
}
func TestFrontierBoundAndConcurrentCompletion(t *testing.T) {
	f := base.NewFrontier(2, 100)
	for n := range 100 {
		if e := f.Observe(2, int64(n)); e != nil {
			t.Fatal(e)
		}
	}
	if f.Observe(2, 100) == nil {
		t.Fatal("unbounded queue")
	}
	var wg sync.WaitGroup
	for n := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if e := f.Durable(2, int64(n)); e != nil {
				t.Error(e)
			}
		}()
	}
	wg.Wait()
	_ = f.Acknowledge(2, func(n int64) {
		if n != 100 {
			t.Fatal(n)
		}
	})
}
