package v1alpha1

import (
	"reflect"
	"strings"
	"testing"
)

func TestBootcImageSpecOmitsLogLevel(t *testing.T) {
	spec := reflect.TypeOf(BootcImageSpec{})
	if spec.NumField() != 2 {
		t.Fatalf("BootcImageSpec fields: %d", spec.NumField())
	}
	for i := 0; i < spec.NumField(); i++ {
		field := spec.Field(i)
		tag := strings.ToLower(field.Tag.Get("json"))
		if strings.Contains(strings.ToLower(field.Name), "log") || strings.Contains(tag, "log") {
			t.Fatal(field.Name)
		}
	}
	if spec.Field(0).Tag.Get("json") != "image" || !strings.HasPrefix(spec.Field(1).Tag.Get("json"), "pullSecretRef") {
		t.Fatal(spec.Field(0).Tag.Get("json"), spec.Field(1).Tag.Get("json"))
	}
}
