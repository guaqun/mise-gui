package mise

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type envExtendedEntry struct {
	Value  string `json:"value"`
	Source string `json:"source"`
	Tool   string `json:"tool"`
}

// ListEnv returns the evaluated environment variables for workDir.
// It tries `mise env --json-extended` first, falling back to `mise env --json`.
func (c *Client) ListEnv(ctx context.Context, workDir string) ([]EnvVar, error) {
	out, _, err := c.Run(ctx, workDir, "env", "--json-extended")
	if err == nil {
		payload := extractJSONPayload(out)
		var ext map[string]envExtendedEntry
		if jsonErr := json.Unmarshal(payload, &ext); jsonErr == nil {
			vars := make([]EnvVar, 0, len(ext))
			for k, v := range ext {
				vars = append(vars, EnvVar{
					Key:    k,
					Value:  v.Value,
					Source: v.Source,
					Tool:   v.Tool,
				})
			}
			slices.SortFunc(vars, func(a, b EnvVar) int {
				return strings.Compare(strings.ToUpper(a.Key), strings.ToUpper(b.Key))
			})
			return vars, nil
		}
	}

	out, _, err = c.Run(ctx, workDir, "env", "--json")
	if err != nil {
		return nil, err
	}
	payload := extractJSONPayload(out)
	if len(payload) == 0 {
		return nil, nil
	}
	var plain map[string]string
	if err := json.Unmarshal(payload, &plain); err != nil {
		return nil, fmt.Errorf("parse mise env --json: %w", err)
	}
	vars := make([]EnvVar, 0, len(plain))
	for k, v := range plain {
		vars = append(vars, EnvVar{
			Key:   k,
			Value: v,
		})
	}
	slices.SortFunc(vars, func(a, b EnvVar) int {
		return strings.Compare(strings.ToUpper(a.Key), strings.ToUpper(b.Key))
	})
	return vars, nil
}
