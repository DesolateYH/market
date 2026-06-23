package task

import "testing"

func TestBrokerFanOut(t *testing.T) {
	b := newBroker()
	sub1, unsub1 := b.subscribe()
	sub2, _ := b.subscribe()

	b.publish(Event{Task: TaskView{ID: "a", Status: StatusRunning}})

	for i, ch := range []<-chan Event{sub1, sub2} {
		ev := <-ch
		if ev.Task.ID != "a" {
			t.Fatalf("subscriber %d got %q, want a", i, ev.Task.ID)
		}
	}

	unsub1()
	b.publish(Event{Task: TaskView{ID: "b"}}) // sub1 unsubscribed: must not panic, sub2 still gets it
	if ev := <-sub2; ev.Task.ID != "b" {
		t.Fatalf("sub2 got %q, want b", ev.Task.ID)
	}
}
