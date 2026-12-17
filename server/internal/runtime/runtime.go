package runtime

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/MoeForge/moejs"
)

const (
	DefaultMemoryLimit = 32 << 20
	DefaultTimeoutMs   = 8000
)

// Host is the capability surface exposed to a running program.
type Host interface {
	Fetch(ctx context.Context, url string, opts map[string]any) (map[string]any, error)
	StateGet(key string) (any, error)
	StateSet(key string, value any) error
	StateDelete(key string) error
	StateList(prefix string) (map[string]any, error)
	SurfacePublish(input map[string]any) (map[string]any, error)
	SurfaceUpdate(id string, input map[string]any) (map[string]any, error)
	SurfaceEnd(id string, input map[string]any) (map[string]any, error)
	SurfaceGet(id string) (any, error)
	SurfaceList() ([]map[string]any, error)
	Secret(name string) (string, bool, error)
	Log(message string, data any) error
}

type RunSpec struct {
	ProgramID string
	VersionID string
	Source    string
	Hook      string
	Input     map[string]any
}

type Engine struct {
	mu          sync.RWMutex
	modules     map[string]*moejs.Module
	MemoryLimit int64
	TimeoutMs   int
}

func New() *Engine {
	return &Engine{
		modules:     map[string]*moejs.Module{},
		MemoryLimit: DefaultMemoryLimit,
		TimeoutMs:   DefaultTimeoutMs,
	}
}

func (e *Engine) compile(versionID, source string) (*moejs.Module, error) {
	e.mu.RLock()
	mod, ok := e.modules[versionID]
	e.mu.RUnlock()
	if ok {
		return mod, nil
	}
	compiled, err := moejs.Compile("program-"+versionID+".mjs", source)
	if err != nil {
		return nil, fmt.Errorf("compile program: %w", err)
	}
	e.mu.Lock()
	if existing, ok := e.modules[versionID]; ok {
		e.mu.Unlock()
		return existing, nil
	}
	e.modules[versionID] = compiled
	e.mu.Unlock()
	return compiled, nil
}

// Invalidate removes a cached compiled module (called when a program is deleted).
func (e *Engine) Invalidate(versionID string) {
	e.mu.Lock()
	delete(e.modules, versionID)
	e.mu.Unlock()
}

// Run executes a program's exported hook synchronously with the provided host.
func (e *Engine) Run(ctx context.Context, spec RunSpec, host Host) error {
	if spec.Hook == "" {
		spec.Hook = "run"
	}
	mod, err := e.compile(spec.VersionID, spec.Source)
	if err != nil {
		return err
	}
	hook, err := mod.Hook(spec.Hook)
	if err != nil {
		return fmt.Errorf("program must export function %s(ctx): %w", spec.Hook, err)
	}
	rt := moejs.NewRuntime(moejs.Options{
		MemoryLimit:        e.MemoryLimit,
		DisableDynamicCode: true,
	})
	if err := rt.SetGlobal("orbipin", buildAPI(ctx, host)); err != nil {
		return err
	}
	if err := rt.Load(mod); err != nil {
		return err
	}
	err = rt.RunContext(ctx, func(rt *moejs.Runtime) error {
		arg, err := rt.FromGo(spec.Input)
		if err != nil {
			return err
		}
		_, err = rt.Call(hook, arg)
		return err
	})
	rt.ClearInterrupt()
	rt.ReleaseCallData()
	return err
}

func buildAPI(ctx context.Context, host Host) map[string]any {
	return map[string]any{
		"fetch": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			url, err := argString(r, args, 0)
			if err != nil {
				return moejs.Undefined(), err
			}
			var opts map[string]any
			if len(args) > 1 && !args[1].IsNullish() {
				raw, err := r.ToGoStrict(args[1])
				if err != nil {
					return moejs.Undefined(), fmt.Errorf("fetch options: %w", err)
				}
				opts, _ = raw.(map[string]any)
			}
			res, err := host.Fetch(ctx, url, opts)
			return toJS(r, res, err)
		}),
		"state": map[string]any{
			"get": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				key, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				v, err := host.StateGet(key)
				if err != nil {
					return moejs.Undefined(), err
				}
				if v == nil {
					return moejs.Null(), nil
				}
				return r.FromGo(v)
			}),
			"set": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				key, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				var val any
				if len(args) > 1 && !args[1].IsUndefined() {
					val, err = r.ToGoStrict(args[1])
					if err != nil {
						return moejs.Undefined(), fmt.Errorf("state value: %w", err)
					}
				}
				if err := host.StateSet(key, val); err != nil {
					return moejs.Undefined(), err
				}
				return r.FromGo(true)
			}),
			"delete": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				key, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				if err := host.StateDelete(key); err != nil {
					return moejs.Undefined(), err
				}
				return r.FromGo(true)
			}),
			"list": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				prefix := ""
				if len(args) > 0 && !args[0].IsNullish() {
					s, err := argString(r, args, 0)
					if err != nil {
						return moejs.Undefined(), err
					}
					prefix = s
				}
				v, err := host.StateList(prefix)
				return toJS(r, v, err)
			}),
		},
		"surface": map[string]any{
			"publish": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				input, err := argMap(r, args, 0, "surface.publish")
				if err != nil {
					return moejs.Undefined(), err
				}
				res, err := host.SurfacePublish(input)
				return toJS(r, res, err)
			}),
			"update": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				id, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				input, err := argMap(r, args, 1, "surface.update")
				if err != nil {
					return moejs.Undefined(), err
				}
				res, err := host.SurfaceUpdate(id, input)
				return toJS(r, res, err)
			}),
			"end": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				id, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				input := map[string]any{}
				if len(args) > 1 && !args[1].IsNullish() {
					raw, err := r.ToGoStrict(args[1])
					if err != nil {
						return moejs.Undefined(), fmt.Errorf("surface.end options: %w", err)
					}
					if m, ok := raw.(map[string]any); ok {
						input = m
					}
				}
				res, err := host.SurfaceEnd(id, input)
				return toJS(r, res, err)
			}),
			"get": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				id, err := argString(r, args, 0)
				if err != nil {
					return moejs.Undefined(), err
				}
				v, err := host.SurfaceGet(id)
				if err != nil {
					return moejs.Undefined(), err
				}
				if v == nil {
					return moejs.Null(), nil
				}
				return r.FromGo(v)
			}),
			"list": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
				v, err := host.SurfaceList()
				return toJS(r, v, err)
			}),
		},
		"secret": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			name, err := argString(r, args, 0)
			if err != nil {
				return moejs.Undefined(), err
			}
			v, ok, err := host.Secret(name)
			if err != nil {
				return moejs.Undefined(), err
			}
			if !ok {
				return moejs.Null(), nil
			}
			return r.FromGo(v)
		}),
		"log": moejs.NativeFunc(func(r *moejs.Realm, _ moejs.Value, args []moejs.Value) (moejs.Value, error) {
			msg, err := argString(r, args, 0)
			if err != nil {
				return moejs.Undefined(), err
			}
			var data any
			if len(args) > 1 && !args[1].IsUndefined() {
				data, err = r.ToGoStrict(args[1])
				if err != nil {
					return moejs.Undefined(), fmt.Errorf("log data: %w", err)
				}
			}
			if err := host.Log(msg, data); err != nil {
				return moejs.Undefined(), err
			}
			return r.FromGo(true)
		}),
	}
}

func toJS(r *moejs.Realm, v any, err error) (moejs.Value, error) {
	if err != nil {
		return moejs.Undefined(), err
	}
	if v == nil {
		return moejs.Null(), nil
	}
	return r.FromGo(v)
}

func argString(r *moejs.Realm, args []moejs.Value, i int) (string, error) {
	v := moejs.Arg(args, i)
	if v.IsUndefined() || v.IsNull() {
		return "", errors.New("missing string argument")
	}
	s, err := r.ToString(v)
	if err != nil {
		return "", err
	}
	return s.GoString(), nil
}

func argMap(r *moejs.Realm, args []moejs.Value, i int, fn string) (map[string]any, error) {
	v := moejs.Arg(args, i)
	if v.IsUndefined() || v.IsNull() {
		return nil, fmt.Errorf("%s requires an object argument", fn)
	}
	raw, err := r.ToGoStrict(v)
	if err != nil {
		return nil, fmt.Errorf("%s argument: %w", fn, err)
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s requires an object argument", fn)
	}
	return m, nil
}
