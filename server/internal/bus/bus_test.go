package bus

import "testing"

func TestLaggingSubscriberMustResynchronize(t *testing.T) {
	b := New()
	slow, closeSlow := b.Subscribe()
	defer closeSlow()
	fast, closeFast := b.Subscribe()
	defer closeFast()
	for i := 0; i <= cap(slow); i++ {
		b.Publish(map[string]any{"seq": i})
		if (<-fast)["seq"] != i {
			t.Fatal("lost message on active subscription")
		}
	}
	for range cap(slow) {
		<-slow
	}
	select {
	case _, ok := <-slow:
		if ok {
			t.Fatal("slow subscriber still receiving events")
		}
	default:
		t.Fatal("a missed update must disconnect the subscriber")
	}
}
