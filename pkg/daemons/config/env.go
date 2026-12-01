package config

import (
	"maps"
	"slices"
	"strings"

	"k8s.io/apimachinery/pkg/util/sets"
)

type EnvSlice []string

// EnvSlice equality only compares the values of keys that are present in both slices;
// a key present in one but not the other is assumed to take the local default value.
// As with os.Cmd.Env, only the last value in the slice for a duplicate key is used.
func (es EnvSlice) Equal(other EnvSlice) bool {
	a := make(map[string]string, len(es))
	for _, e := range es {
		k, v, _ := strings.Cut(e, "=")
		a[k] = v
	}
	b := make(map[string]string, len(other))
	for _, e := range other {
		k, v, _ := strings.Cut(e, "=")
		b[k] = v
	}
	aKeys := sets.New[string](slices.Collect(maps.Keys(a))...)
	bKeys := sets.New[string](slices.Collect(maps.Keys(b))...)
	for _, k := range aKeys.Intersection(bKeys).UnsortedList() {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}
