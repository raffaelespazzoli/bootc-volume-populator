package v1alpha1

import (
	"reflect"
	"strings"
	"testing"
)

func TestBootcImageSpecIsImageOnly(t *testing.T) {
	spec := reflect.TypeOf(BootcImageSpec{})
	if spec.NumField() != 1 {
		t.Fatalf("BootcImageSpec fields: %d", spec.NumField())
	}
	field := spec.Field(0)
	tag := strings.ToLower(field.Tag.Get("json"))
	if strings.Contains(strings.ToLower(field.Name), "log") || strings.Contains(tag, "log") {
		t.Fatal(field.Name)
	}
	if field.Tag.Get("json") != "image" {
		t.Fatal(field.Tag.Get("json"))
	}
}
