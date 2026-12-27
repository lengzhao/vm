package assembly_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/lengzhao/pluginkit"
	"github.com/lengzhao/vm/assembly"
)

type preparedService struct{ fail bool }

func (p *preparedService) Prepare(context.Context) error {
	rollbackEvents = append(rollbackEvents, "prepare")
	if p.fail {
		return rollbackFailure
	}
	return nil
}
func (*preparedService) Close(context.Context) error {
	rollbackEvents = append(rollbackEvents, "close")
	return nil
}

type consumer struct{ Shared *preparedService }

func init() {
	pluginkit.Register("test/typed-service", func(c struct {
		Fail bool `json:"fail"`
	}) (*preparedService, error) {
		return &preparedService{fail: c.Fail}, nil
	})
	pluginkit.Register("test/typed-consumer", func(_ struct{}, d struct {
		Shared *preparedService `json:"shared"`
	}) (*consumer, error) {
		return &consumer{d.Shared}, nil
	})
}
func TestTypedLifecycle(t *testing.T) {
	rollbackMu.Lock()
	defer rollbackMu.Unlock()
	type deps struct {
		Shared   *preparedService `json:"shared"`
		Consumer *consumer        `json:"consumer"`
	}
	for _, fail := range []bool{true, false} {
		rollbackEvents = nil
		graph := map[string]any{
			"shared":   map[string]any{"use": "test/typed-service", "config": map[string]any{"fail": fail}},
			"consumer": map[string]any{"use": "test/typed-consumer", "deps": map[string]any{"shared": "shared"}},
		}
		d, rt, err := assembly.BuildInto[deps](t.Context(), graph)
		if fail {
			if !errors.Is(err, rollbackFailure) || rt != nil || d != (deps{}) {
				t.Fatalf("partial result %+v %v", d, err)
			}
		} else {
			if err != nil || d.Shared == nil || d.Consumer.Shared != d.Shared {
				t.Fatalf("shared binding %+v %v", d, err)
			}
			for range 2 {
				if err := rt.Stop(t.Context()); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !reflect.DeepEqual(rollbackEvents, []string{"prepare", "close"}) {
			t.Fatal(rollbackEvents)
		}
	}
}

// A plugin shared by a managed PluginKit host and a VM host may implement
// both protocols. VM assembly must acquire and release it exactly once.
type dualService struct{ preparedService }

func (*dualService) Start(context.Context) error {
	rollbackEvents = append(rollbackEvents, "start")
	return nil
}
func (*dualService) Stop(context.Context) error {
	rollbackEvents = append(rollbackEvents, "stop")
	return nil
}

func init() {
	pluginkit.Register("test/dual-lifecycle", func() (*dualService, error) { return &dualService{}, nil })
}

func TestTypedLifecyclePrecedenceAndValidation(t *testing.T) {
	rollbackMu.Lock()
	defer rollbackMu.Unlock()
	rollbackEvents = nil
	type target struct {
		Base *preparedService `json:"shared"`
		Dual *dualService     `json:"dual"`
	}
	graph := map[string]any{"shared": map[string]any{"use": "test/typed-service"}}
	if _, rt, err := assembly.BuildInto[target](t.Context(), graph); err == nil || rt != nil || len(rollbackEvents) != 0 {
		t.Fatalf("missing binding: %v %v", err, rollbackEvents)
	}
	graph["dual"] = map[string]any{"use": "test/dual-lifecycle"}
	_, rt, err := assembly.BuildInto[target](t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rollbackEvents, []string{"start", "prepare", "close", "stop"}) && !reflect.DeepEqual(rollbackEvents, []string{"prepare", "start", "stop", "close"}) {
		t.Fatal(rollbackEvents)
	}
}
