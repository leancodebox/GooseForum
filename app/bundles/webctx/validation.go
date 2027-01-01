package webctx

import "github.com/go-playground/validator/v10"

// BindingValidator handles transport requirements (400). Business rules
// tagged "validate" retain their separate API error envelope.
type BindingValidator struct{}

var binding = func() *validator.Validate {
	v := validator.New()
	v.SetTagName("binding")
	return v
}()

func (BindingValidator) Validate(out any) error { return binding.Struct(out) }
