package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestContainerSetting(t *testing.T) {
	parse := func(args []string, env map[string]string) (options, int, string) {
		var errs bytes.Buffer
		if env == nil {
			env = map[string]string{}
		}
		if env["LLAMADASH_CONFIG"] == "" {
			env["LLAMADASH_CONFIG"] = writeConf(t, "")
		}
		o, _, code := parseArgs(args, envFn(env), &errs)
		return o, code, errs.String()
	}
	if o, code, _ := parse(nil, nil); code != -1 || o.container != "" {
		t.Fatalf("default: code %d, %q", code, o.container)
	}
	for v, want := range map[string]string{
		"llama-server":           "llama-server",
		" llama_main.2 ":         "llama_main.2",
		"/llama":                 "llama", // docker inspect's form
		strings.Repeat("a", 128): strings.Repeat("a", 128),
	} {
		if o, code, errs := parse(nil, map[string]string{"LLAMADASH_CONTAINER": v}); code != -1 || o.container != want {
			t.Errorf("LLAMADASH_CONTAINER=%q: code %d, %q %s", v, code, o.container, errs)
		}
	}
	for _, v := range []string{"-llama", ".llama", "lla ma", "llama,other", "lla\x1bma", "näme", "a/b", strings.Repeat("a", 129)} {
		_, code, errs := parse(nil, map[string]string{"LLAMADASH_CONTAINER": v})
		if code != 2 || !strings.Contains(errs, "llamadash: --container (LLAMADASH_CONTAINER) must be a Docker container name") {
			t.Errorf("LLAMADASH_CONTAINER=%q: code %d, %q", v, code, errs)
		}
	}
	if o, code, _ := parse([]string{"--container", "flag-one"}, map[string]string{"LLAMADASH_CONTAINER": "env-one"}); code != -1 || o.container != "flag-one" {
		t.Errorf("flag over setting: code %d, %q", code, o.container)
	}
	conf := writeConf(t, "LLAMADASH_CONTAINER=llama-main\n")
	if o, code, errs := parse(nil, map[string]string{"LLAMADASH_CONFIG": conf}); code != -1 || o.container != "llama-main" {
		t.Errorf("settings file: code %d, %q %s", code, o.container, errs)
	}
}
