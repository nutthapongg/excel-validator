package rules

type Validator interface {
	Type() string
	Validate(ruleCfg map[string]any, row map[string]any, ctx *Context) []Error
}

type Registry struct{ m map[string]Validator }

func NewRegistry() *Registry               { return &Registry{m: map[string]Validator{}} }
func (r *Registry) Register(v Validator)   { r.m[v.Type()] = v }
func (r *Registry) Get(t string) Validator { return r.m[t] }
