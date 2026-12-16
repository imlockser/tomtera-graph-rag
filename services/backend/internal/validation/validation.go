// Package validation provides data validation utilities.
package validation

import (
	"strings"

	"github.com/go-playground/validator/v10"
)

var validate = validator.New(
	validator.WithRequiredStructEnabled(),
)

func init() {
	err := validate.RegisterValidation("notblank", func(fl validator.FieldLevel) bool {
		return strings.TrimSpace(fl.Field().String()) != ""
	})
	if err != nil {
		panic(err)
	}
}

func Struct(data any) error {
	return validate.Struct(data)
}
