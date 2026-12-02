package validate

import (
	"errors"
	"reflect"
	"strings"

	"github.com/go-playground/locales/zh"
	ut "github.com/go-playground/universal-translator"
	"github.com/go-playground/validator/v10"
	zhTranslations "github.com/go-playground/validator/v10/translations/zh"
)

var (
	t ut.Translator
	v *validator.Validate
)

// init 在任何校验发生前注册只读校验器和中文翻译
func init() {
	v = validator.New()
	uni := ut.New(zh.New(), zh.New())
	t, _ = uni.GetTranslator("zh")
	_ = zhTranslations.RegisterDefaultTranslations(v, t)
}

// Validate 校验结构体，可排除由调用方另行处理的字段
func Validate(data any, excludedFields ...string) error {
	if data == nil || v == nil || t == nil {
		return nil
	}
	value := reflect.ValueOf(data)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil
	}
	return validateStruct(data, excludedFields...)
}

// validateStruct 校验结构体，ValidationErrors 翻译为中文
func validateStruct(data any, excludedFields ...string) error {
	err := v.StructExcept(data, excludedFields...)
	if err == nil {
		return nil
	}

	if ver, ok := errors.AsType[validator.ValidationErrors](err); ok {
		var b strings.Builder
		for _, fe := range ver {
			b.WriteString(fe.Translate(t))
			b.WriteString("; ")
		}
		return errors.New(strings.TrimSuffix(b.String(), "; "))
	}

	return err
}
