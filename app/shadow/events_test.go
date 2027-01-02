package shadow_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/ThreeDotsLabs/watermill/components/cqrs"
	"github.com/leancodebox/GooseForum/app/bundles/eventbus"
	"github.com/leancodebox/GooseForum/app/shadow"
	local "github.com/leancodebox/GooseForum/shadow"
)

type testEvent struct{ ID int }

func TestEventRegistration(t *testing.T) {
	var r shadow.Registry
	handle := func(context.Context, *testEvent) error { return nil }
	shadow.OnEvent(&r, "audit", handle)
	for _, tc := range []struct {
		name string
		fn   func(context.Context, *testEvent) error
	}{{" ", handle}, {" audit ", handle}, {"missing", nil}} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("accepted invalid registration")
				}
			}()
			shadow.OnEvent(&r, tc.name, tc.fn)
		})
	}
	if len(r.EventHandlers()) != 1 {
		t.Fatal("invalid registrations changed the registry")
	}
}

func TestHandlerFailure(t *testing.T) {
	var r shadow.Registry
	failure := errors.New("retry")
	shadow.OnEvent(&r, "retry", func(context.Context, *testEvent) error { return failure })
	shadow.OnEvent(&r, "panic", func(context.Context, *testEvent) error { panic("broken extension") })
	handlers := r.EventHandlers()
	if err := handlers[0].Handle(t.Context(), &testEvent{}); err != failure {
		t.Fatal("handler error did not reach retry middleware")
	}
	if err := handlers[1].Handle(t.Context(), &testEvent{}); err != nil {
		t.Fatal("panic should be logged and acknowledged")
	}
}

func TestShadowEventDelivery(t *testing.T) {
	// The application event bus starts only once per process.
	if os.Getenv("GF_SHADOW_EVENT_CHILD") == "" {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestShadowEventDelivery$")
		cmd.Env = append(os.Environ(), "GF_SHADOW_EVENT_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return
	}
	shadow.Local = shadow.Registry{}
	received := make(chan string, 3)
	handler := func(name string) func(context.Context, *testEvent) error {
		return func(_ context.Context, event *testEvent) error {
			if event.ID == 42 {
				received <- name
			}
			return nil
		}
	}
	builtin := cqrs.NewEventHandler("audit", handler("builtin"))
	local.OnEvent("audit", handler("audit"))
	local.OnEvent("notify", handler("notify"))
	handlers := append([]cqrs.EventHandler{builtin}, shadow.Local.EventHandlers()...)
	if err := eventbus.Start(handlers...); err != nil {
		t.Fatal(err)
	}
	defer eventbus.Close()
	if err := local.PublishEvent(t.Context(), (*testEvent)(nil)); err == nil {
		t.Fatal("accepted a nil event")
	}
	if err := local.PublishEvent(t.Context(), &testEvent{ID: 42}); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"builtin": true, "audit": true, "notify": true}
	timeout := time.After(2 * time.Second)
	for len(want) > 0 {
		select {
		case name := <-received:
			if !want[name] {
				t.Fatalf("unexpected delivery to %s", name)
			}
			delete(want, name)
		case <-timeout:
			t.Fatalf("missing deliveries: %v", want)
		}
	}
}
