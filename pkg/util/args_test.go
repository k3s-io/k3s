package util

import (
	"maps"
	"reflect"
	"testing"
)

func Test_UnitAddFeatureGate(t *testing.T) {
	type args struct {
		currentArg  string
		featureGate string
	}
	tests := []struct {
		name string
		args args
		want string
	}{
		{
			name: "Feature gate added to empty arg",
			args: args{
				currentArg:  "",
				featureGate: "SupportPodPidsLimit=false",
			},
			want: "SupportPodPidsLimit=false",
		},
		{
			name: "Feature gate added to existing arg",
			args: args{
				currentArg:  "SupportPodPidsLimit=false",
				featureGate: "DevicePlugins=false",
			},
			want: "SupportPodPidsLimit=false,DevicePlugins=false",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := AddFeatureGate(tt.args.currentArg, tt.args.featureGate)
			if got != tt.want {
				t.Errorf("error, should be %s, but got %s", tt.want, got)
			}
		})
	}
}

func Test_UnitArgValue(t *testing.T) {
	type ret struct {
		val string
		ok  bool
	}
	type args struct {
		searchArg string
		extraArgs []string
	}
	tests := []struct {
		name string
		args args
		want ret
	}{
		{
			name: "Value is returned for matching arg",
			args: args{
				searchArg: "tls-min-version",
				extraArgs: []string{"--tls-min-version=VersionTLS12"},
			},
			want: ret{"VersionTLS12", true},
		},
		{
			name: "First matching value is returned",
			args: args{
				searchArg: "tls-min-version",
				extraArgs: []string{"--tls-min-version=VersionTLS12", "--tls-min-version=VersionTLS13"},
			},
			want: ret{"VersionTLS12", true},
		},
		{
			name: "Empty string is returned when arg is not present",
			args: args{
				searchArg: "tls-min-version",
				extraArgs: []string{"--feature-gates=Foo=true"},
			},
			want: ret{"", false},
		},
		{
			name: "Value containing equals sign is preserved",
			args: args{
				searchArg: "feature-gates",
				extraArgs: []string{"--feature-gates=Foo=true"},
			},
			want: ret{"Foo=true", true},
		},
		{
			name: "Matching arg without a value returns empty string",
			args: args{
				searchArg: "tls-min-version",
				extraArgs: []string{"--tls-min-version"},
			},
			want: ret{"", true},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if val, ok := ArgValue(tt.args.searchArg, tt.args.extraArgs); val != tt.want.val || ok != tt.want.ok {
				t.Errorf("ArgValue() = %q, %v, want %q, %v", val, ok, tt.want.val, tt.want.ok)
			}
		})
	}
}

func Test_UnitGetArgs(t *testing.T) {
	type args struct {
		argsMap   map[string]string
		extraArgs []string
	}
	tests := []struct {
		name string
		args args
		want []string
	}{
		{
			name: "Default Test",
			args: args{
				argsMap: map[string]string{
					"aaa": "A",
					"bbb": "B",
					"ccc": "C",
					"ddd": "d",
					"eee": "e",
					"fff": "f",
					"ggg": "g",
					"hhh": "h",
				},
				extraArgs: []string{
					"bbb=BB",
					"ddd=DD",
					"iii=II",
				},
			},

			want: []string{
				"--aaa=A",
				"--bbb=BB",
				"--ccc=C",
				"--ddd=DD",
				"--eee=e",
				"--fff=f",
				"--ggg=g",
				"--hhh=h",
				"--iii=II",
			},
		},
		{
			name: "Args with existing hyphens Test",
			args: args{
				argsMap: map[string]string{
					"aaa": "A",
					"bbb": "B",
					"ccc": "C",
					"ddd": "d",
					"eee": "e",
					"fff": "f",
					"ggg": "g",
					"hhh": "h",
				},
				extraArgs: []string{
					"--bbb=BB",
					"--ddd=DD",
					"--iii=II",
				},
			},

			want: []string{
				"--aaa=A",
				"--bbb=BB",
				"--ccc=C",
				"--ddd=DD",
				"--eee=e",
				"--fff=f",
				"--ggg=g",
				"--hhh=h",
				"--iii=II",
			},
		},
		{
			name: "Multiple args with defaults Test",
			args: args{
				argsMap: map[string]string{
					"aaa": "A",
					"bbb": "B",
				},
				extraArgs: []string{
					"--ccc=C",
					"--bbb=DD",
					"--bbb=AA",
				},
			},

			want: []string{
				"--aaa=A",
				"--bbb=DD",
				"--bbb=AA",
				"--ccc=C",
			},
		},
		{
			name: "Multiple args with defaults and prefix",
			args: args{
				argsMap: map[string]string{
					"aaa": "A",
					"bbb": "B",
				},
				extraArgs: []string{
					"--ccc=C",
					"--bbb-=DD",
				},
			},

			want: []string{
				"--aaa=A",
				"--bbb=DD",
				"--bbb=B",
				"--ccc=C",
			},
		},
		{
			name: "Multiple args with defaults and suffix",
			args: args{
				argsMap: map[string]string{
					"aaa": "A",
					"bbb": "B",
				},
				extraArgs: []string{
					"--ccc=C",
					"--bbb+=DD",
				},
			},

			want: []string{
				"--aaa=A",
				"--bbb=B",
				"--bbb=DD",
				"--ccc=C",
			},
		},
		{
			name: "Mixed repeated args use the default only on the first occurrence",
			args: args{
				argsMap: map[string]string{"a": "A", "b": "B"},
				extraArgs: []string{
					"a=X", "--a+=Y", "a-=Z",
					"b+=C", "b+=D", "b-=E", "b-=F", "b=G",
				},
			},
			want: []string{
				"--a=Z", "--a=X", "--a=Y",
				"--b=F", "--b=E", "--b=B", "--b=C", "--b=D", "--b=G",
			},
		},
		{
			name: "Initial keys with and without leading hyphens remain distinct",
			args: args{
				argsMap:   map[string]string{"--a": "A", "a": "B"},
				extraArgs: []string{"--a=C"},
			},
			want: []string{"--a=A", "--a=C"},
		},
		{
			name: "Prefix and suffix without defaults",
			args: args{extraArgs: []string{"a+=X", "a-=Y"}},
			want: []string{"--a=Y", "--a=X"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			initial := maps.Clone(tt.args.argsMap)
			for call := 1; call <= 2; call++ {
				if got := GetArgs(tt.args.argsMap, tt.args.extraArgs); !reflect.DeepEqual(got, tt.want) {
					t.Errorf("GetArgs() call %d = %v, want %v", call, got, tt.want)
				}
			}
			if !maps.Equal(tt.args.argsMap, initial) {
				t.Errorf("GetArgs() changed initial args from %v to %v", initial, tt.args.argsMap)
			}
		})
	}
}

func Test_UnitGetArgsConcurrent(t *testing.T) {
	initial := map[string]string{"a": "A"}
	override := make(chan []string)
	go func() {
		override <- GetArgs(initial, []string{"a=B"})
	}()

	if got := GetArgs(initial, nil); !reflect.DeepEqual(got, []string{"--a=A"}) {
		t.Errorf("GetArgs() with defaults = %v, want [--a=A]", got)
	}
	if got := <-override; !reflect.DeepEqual(got, []string{"--a=B"}) {
		t.Errorf("GetArgs() with override = %v, want [--a=B]", got)
	}
}
