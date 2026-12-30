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

func TestTypedValidationBeforePrepare(t *testing.T) {
	rollbackMu.Lock()
	defer rollbackMu.Unlock()
	rollbackEvents = nil
	type target struct {
		Base  *preparedService `json:"shared"`
		Other *preparedService `json:"other"`
	}
	graph := map[string]any{"shared": map[string]any{"use": "test/typed-service"}}
	if _, rt, err := assembly.BuildInto[target](t.Context(), graph); err == nil || rt != nil || len(rollbackEvents) != 0 {
		t.Fatalf("missing binding: %v %v", err, rollbackEvents)
	}
	graph["other"] = map[string]any{"use": "test/typed-service"}
	_, rt, err := assembly.BuildInto[target](t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rollbackEvents, []string{"prepare", "prepare", "close", "close"}) {
		t.Fatal(rollbackEvents)
	}
}

func TestServiceRootsShareOneLifecycle(t *testing.T) {
	rollbackMu.Lock()
	defer rollbackMu.Unlock()
	rollbackEvents = nil
	type services struct {
		First        *consumer `json:"first"`
		Second       *consumer `json:"second"`
		Dependencies []any     `json:"dependencies"`
	}
	cfg := assembly.Config{Plugins: map[string]any{"shared": map[string]any{"use": "test/typed-service"}}}
	for _, id := range []string{"first", "second"} {
		cfg.Plugins[id] = map[string]any{"use": "test/typed-consumer", "deps": map[string]any{"shared": "shared"}}
	}
	for _, roots := range [][]string{{"first", "first"}, {"missing"}, {"dependencies"}, {""}} {
		cfg.Roots = roots
		if _, life, err := assembly.BuildServices[services](t.Context(), cfg); err == nil || life != nil || len(rollbackEvents) != 0 {
			t.Fatalf("invalid roots %v activated", roots)
		}
	}
	cfg.Roots = []string{"first", "second"}
	s, life, err := assembly.BuildServices[services](t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := life.Stop(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.First.Shared == nil || s.First.Shared != s.Second.Shared || !reflect.DeepEqual(rollbackEvents, []string{"prepare", "close"}) {
		t.Fatalf("services %+v events %v", s, rollbackEvents)
	}
}
