package cli

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"
)

// cmdConfigShow prints the effective configuration of the files, the defaults and the
// environment, with the source of each value: office config show [--json]. This includes the
// connection (hub, tenant, certificate, key and the active hub profile) with the flags of the
// connection, such as --hub-profile. The flags of the other settings are not part of it; they
// override what it shows. A key is never shown, only whether the variable that
// agent.wake.key-env names is set.
func cmdConfigShow(e *env, fs *flag.FlagSet) func([]string) error {
	return func(args []string) error {
		if err := noArgs(args); err != nil {
			return err
		}
		start, err := os.Getwd()
		if err != nil {
			return err
		}
		s, files, err := loadConfig(start)
		if err != nil {
			return err
		}
		conn, _, err := loadConnection(start, visitedFlags(fs, connectionFlagNames))
		if err != nil {
			return err
		}
		for k, v := range conn.Settings {
			s[k] = v
		}
		profile := conn.Settings.str(keyHubProfile)
		if v := os.Getenv(EnvSession); v != "" {
			s.apply(layer{src: source{Kind: sourceEnv, From: EnvSession}, values: map[string]any{keySession: v}})
		}
		unused := s.unused()
		keyEnv := s.str(keyKeyEnv)
		keySet := os.Getenv(keyEnv) != ""
		if e.json {
			type entry struct {
				Key    string `json:"key"`
				Value  any    `json:"value"`
				Unused bool   `json:"unused,omitempty"`
				source
			}
			out := struct {
				Files    []configFileInfo `json:"files"`
				Profile  *string          `json:"profile"`
				Settings []entry          `json:"settings"`
				KeySet   bool             `json:"keySet"`
			}{Files: files, Settings: []entry{}, KeySet: keySet}
			if profile != "" {
				out.Profile = &profile
			}
			for _, k := range s.keys() {
				out.Settings = append(out.Settings, entry{Key: k, Value: configValue(s[k].Value), Unused: contains(unused, k), source: s[k].Source})
			}
			e.printJSON(out)
			return nil
		}
		for _, f := range files {
			state := "not found"
			if f.Found {
				state = "read"
			}
			fmt.Fprintf(e.stdout, "%s file: %s (%s)\n", f.Kind, f.Path, state)
		}
		if profile != "" {
			fmt.Fprintf(e.stdout, "hub profile: %s (%s)\n", profile, s[keyHubProfile].Source)
		} else {
			fmt.Fprintln(e.stdout, "hub profile: none")
		}
		fmt.Fprintln(e.stdout)
		w := tabwriter.NewWriter(e.stdout, 0, 4, 2, ' ', 0)
		for _, k := range s.keys() {
			note := s[k].Source.String()
			if contains(unused, k) {
				note += "; not used by the wake strategy " + s.str(keyStrategy)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", k, showValue(s[k].Value), note)
		}
		w.Flush()
		state := "not set"
		if keySet {
			state = "set"
		}
		fmt.Fprintf(e.stdout, "\nthe key variable %s is %s\n", keyEnv, state)
		return nil
	}
}

// showValue formats a value for the text output.
func showValue(v any) string {
	switch x := v.(type) {
	case string:
		return fmt.Sprintf("%q", x)
	case []string:
		q := make([]string, len(x))
		for i, s := range x {
			q[i] = fmt.Sprintf("%q", s)
		}
		return "[" + strings.Join(q, ", ") + "]"
	case map[string]string:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		q := make([]string, len(keys))
		for i, k := range keys {
			q[i] = fmt.Sprintf("%s: %q", k, x[k])
		}
		return "{" + strings.Join(q, ", ") + "}"
	}
	return fmt.Sprint(configValue(v))
}
