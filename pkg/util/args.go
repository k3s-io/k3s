package util

import (
	"fmt"
	"slices"
	"strings"
)

const hyphens = "--"

// ArgValue returns the value of the first matching arg in the provided list.
func ArgValue(searchArg string, extraArgs []string) (string, bool) {
	for _, unsplitArg := range extraArgs {
		unsplitArg = strings.TrimPrefix(unsplitArg, hyphens)
		// arg is flag with no value
		if unsplitArg == searchArg {
			return "", true
		}
		// arg is = joined flag-value pair
		if k, v, ok := strings.Cut(unsplitArg, "="); ok && k == searchArg && len(v) > 0 {
			return v, true
		}
	}
	return "", false
}

// GetArgs appends extra arguments to existing arguments with logic to override any default
// arguments whilst also allowing to prefix and suffix default string slice arguments.
func GetArgs(initialArgs map[string]string, extraArgs []string) []string {
	multiArgs := make(map[string][]string)

	for _, unsplitArg := range extraArgs {
		splitArg := strings.SplitN(strings.TrimPrefix(unsplitArg, hyphens), "=", 2)
		arg := splitArg[0]
		value := "true"
		if len(splitArg) > 1 {
			value = splitArg[1]
		}

		cleanedArg := strings.TrimRight(arg, "-+")
		values, found := multiArgs[cleanedArg]
		// Keep the default only if the first occurrence ends in + or -.
		if !found && cleanedArg != arg {
			if initialValue, ok := initialArgs[cleanedArg]; ok {
				values = append(values, initialValue)
			}
		}

		if strings.HasSuffix(arg, "-") {
			multiArgs[cleanedArg] = slices.Insert(values, 0, value)
		} else {
			multiArgs[cleanedArg] = append(values, value)
		}
	}

	// Add any remaining initial args to the map
	for arg, value := range initialArgs {
		if _, found := multiArgs[arg]; !found {
			multiArgs[arg] = []string{value}
		}
	}

	// Get args so we can output them sorted whilst preserving the order of
	// repeated keys
	var keys []string
	for arg := range multiArgs {
		keys = append(keys, arg)
	}
	slices.Sort(keys)

	var args []string
	for _, arg := range keys {
		values := multiArgs[arg]
		for _, value := range values {
			cmd := fmt.Sprintf("%s%s=%s", hyphens, strings.TrimPrefix(arg, hyphens), value)
			args = append(args, cmd)
		}
	}

	return args
}

// AddFeatureGate correctly appends a feature gate key pair to the feature gates CLI switch.
func AddFeatureGate(current, toAdd string) string {
	if current == "" {
		return toAdd
	}
	return current + "," + toAdd
}
