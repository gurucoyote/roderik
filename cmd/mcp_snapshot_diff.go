package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var snapshotRefPrefixRe = regexp.MustCompile(`^\s*@e\d+\s+`)

type snapshotDiffOptions struct {
	IgnoreRoles     map[string]struct{}
	IgnoreSelectors []string
	IgnoreTextRegex []*regexp.Regexp
	MaxItems        int
}

func runMCPSnapshotDiffTool(ctx context.Context, runtime *mcpDaemonRuntime, args map[string]any) (string, error) {
	fromRaw, hasFrom := args["from"]
	toRaw, hasTo := args["to"]

	opts, err := parseSnapshotDiffOptions(args)
	if err != nil {
		return "", err
	}

	var (
		mode        = "previous_current"
		hasPrevious bool
		fromState   mcpSnapshotState
		toState     mcpSnapshotState
	)

	if hasFrom || hasTo {
		mode = "explicit"
		if !hasFrom || !hasTo {
			return "", fmt.Errorf("snapshot_diff: explicit mode requires both from and to")
		}
		fromState, err = parseSnapshotStateFromAny(fromRaw, opts)
		if err != nil {
			return "", fmt.Errorf("snapshot_diff: parse from snapshot: %w", err)
		}
		toState, err = parseSnapshotStateFromAny(toRaw, opts)
		if err != nil {
			return "", fmt.Errorf("snapshot_diff: parse to snapshot: %w", err)
		}
		hasPrevious = true
	} else {
		backend, backendErr := resolveBackendFromArgs(args, mcpBackendHeadless)
		if backendErr != nil {
			return "", fmt.Errorf("snapshot_diff: %w", backendErr)
		}
		if runtime == nil {
			return "", fmt.Errorf("snapshot_diff: daemon runtime unavailable")
		}
		rawSnapshotArgs := stripSnapshotDiffControlParams(args)
		payload, callErr := runMCPDaemonAction(ctx, runtime, "snapshot", rawSnapshotArgs, mcpBackendHeadless)
		if callErr != nil {
			return "", callErr
		}
		toState, err = parseSnapshotStateFromAny(payload, opts)
		if err != nil {
			return "", fmt.Errorf("snapshot_diff: parse current snapshot: %w", err)
		}
		fromState, hasPrevious = runtime.lastSnapshot(backend)
		runtime.setLastSnapshot(backend, toState)
	}

	payload := buildSnapshotDiffPayload(mode, hasPrevious, fromState, toState, opts.MaxItems)
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", fmt.Errorf("snapshot_diff: marshal response: %w", err)
	}
	return string(raw), nil
}

func parseSnapshotDiffOptions(args map[string]any) (snapshotDiffOptions, error) {
	options := snapshotDiffOptions{
		IgnoreRoles:     map[string]struct{}{},
		IgnoreSelectors: parseStringListArg(args["ignore_selectors"]),
		MaxItems:        20,
	}
	if max, ok := toIntArg(args["max_items"]); ok && max > 0 {
		options.MaxItems = max
	}

	for _, role := range parseStringListArg(args["ignore_roles"]) {
		trimmed := strings.ToLower(strings.TrimSpace(role))
		if trimmed != "" {
			options.IgnoreRoles[trimmed] = struct{}{}
		}
	}

	for _, pattern := range parseStringListArg(args["ignore_text_regex"]) {
		compiled, err := regexp.Compile(pattern)
		if err != nil {
			return snapshotDiffOptions{}, fmt.Errorf("invalid ignore_text_regex %q: %w", pattern, err)
		}
		options.IgnoreTextRegex = append(options.IgnoreTextRegex, compiled)
	}

	return options, nil
}

func parseSnapshotStateFromAny(raw any, opts snapshotDiffOptions) (mcpSnapshotState, error) {
	object, ok := raw.(map[string]any)
	if !ok {
		return mcpSnapshotState{}, fmt.Errorf("snapshot payload must be an object")
	}
	text := strings.TrimSpace(stringArgFromAny(object["text"]))
	refsValid, _ := toBoolAny(object["refs_valid"])
	refsGeneration, _ := toIntArg(object["refs_generation"])

	state := mcpSnapshotState{
		Text:           text,
		Lines:          normalizeSnapshotLines(text, opts.IgnoreTextRegex),
		Refs:           parseSnapshotRefSignatures(object["refs"], opts),
		RefsGeneration: refsGeneration,
		RefsValid:      refsValid,
	}
	return state, nil
}

func parseSnapshotRefSignatures(raw any, opts snapshotDiffOptions) []string {
	refsMap, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	signatures := make([]string, 0, len(refsMap))
	for _, value := range refsMap {
		ref, ok := value.(map[string]any)
		if !ok {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(stringArgFromAny(ref["role"])))
		if role != "" {
			if _, ignored := opts.IgnoreRoles[role]; ignored {
				continue
			}
		}
		name := strings.TrimSpace(stringArgFromAny(ref["name"]))
		selector := strings.TrimSpace(stringArgFromAny(ref["selector"]))
		if selector != "" && selectorIsIgnored(selector, opts.IgnoreSelectors) {
			continue
		}
		signatures = append(signatures, fmt.Sprintf("%s|%s|%s", role, name, selector))
	}
	sort.Strings(signatures)
	return signatures
}

func selectorIsIgnored(selector string, ignores []string) bool {
	if selector == "" || len(ignores) == 0 {
		return false
	}
	lowerSelector := strings.ToLower(selector)
	for _, ignore := range ignores {
		if strings.Contains(lowerSelector, strings.ToLower(strings.TrimSpace(ignore))) {
			return true
		}
	}
	return false
}

func normalizeSnapshotLines(text string, ignoreRegex []*regexp.Regexp) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	rawLines := strings.Split(text, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		normalized := strings.TrimSpace(snapshotRefPrefixRe.ReplaceAllString(strings.TrimSpace(line), ""))
		if normalized == "" {
			continue
		}
		ignored := false
		for _, pattern := range ignoreRegex {
			if pattern.MatchString(normalized) {
				ignored = true
				break
			}
		}
		if ignored {
			continue
		}
		lines = append(lines, normalized)
	}
	sort.Strings(lines)
	return lines
}

func buildSnapshotDiffPayload(mode string, hasPrevious bool, fromState, toState mcpSnapshotState, maxItems int) map[string]any {
	if !hasPrevious {
		return map[string]any{
			"mode":            mode,
			"has_previous":    false,
			"from_generation": fromState.RefsGeneration,
			"to_generation":   toState.RefsGeneration,
			"counts": map[string]int{
				"added":   0,
				"removed": 0,
				"changed": 0,
			},
			"ref_counts": map[string]int{
				"added":   0,
				"removed": 0,
				"changed": 0,
			},
			"unchanged": true,
			"message":   "no previous snapshot available; baseline recorded",
		}
	}

	addedLines, removedLines := multisetDiff(fromState.Lines, toState.Lines)
	addedRefs, removedRefs := multisetDiff(fromState.Refs, toState.Refs)
	lineChanged := len(addedLines) + len(removedLines)
	refChanged := len(addedRefs) + len(removedRefs)

	return map[string]any{
		"mode":            mode,
		"has_previous":    true,
		"from_generation": fromState.RefsGeneration,
		"to_generation":   toState.RefsGeneration,
		"from_refs_valid": fromState.RefsValid,
		"to_refs_valid":   toState.RefsValid,
		"counts": map[string]int{
			"added":   len(addedLines),
			"removed": len(removedLines),
			"changed": lineChanged,
		},
		"ref_counts": map[string]int{
			"added":   len(addedRefs),
			"removed": len(removedRefs),
			"changed": refChanged,
		},
		"added_lines":   limitSnapshotItems(addedLines, maxItems),
		"removed_lines": limitSnapshotItems(removedLines, maxItems),
		"added_refs":    limitSnapshotItems(addedRefs, maxItems),
		"removed_refs":  limitSnapshotItems(removedRefs, maxItems),
		"unchanged":     lineChanged == 0 && refChanged == 0,
	}
}

func limitSnapshotItems(items []string, max int) []string {
	if max <= 0 || len(items) <= max {
		return items
	}
	return items[:max]
}

func multisetDiff(from []string, to []string) (added []string, removed []string) {
	fromCounts := make(map[string]int, len(from))
	for _, value := range from {
		fromCounts[value]++
	}
	toCounts := make(map[string]int, len(to))
	for _, value := range to {
		toCounts[value]++
	}

	keys := make(map[string]struct{}, len(fromCounts)+len(toCounts))
	for key := range fromCounts {
		keys[key] = struct{}{}
	}
	for key := range toCounts {
		keys[key] = struct{}{}
	}

	sortedKeys := make([]string, 0, len(keys))
	for key := range keys {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Strings(sortedKeys)

	for _, key := range sortedKeys {
		delta := toCounts[key] - fromCounts[key]
		switch {
		case delta > 0:
			for idx := 0; idx < delta; idx++ {
				added = append(added, key)
			}
		case delta < 0:
			for idx := 0; idx < -delta; idx++ {
				removed = append(removed, key)
			}
		}
	}
	return added, removed
}

func parseStringListArg(raw any) []string {
	switch typed := raw.(type) {
	case nil:
		return nil
	case string:
		parts := strings.Split(typed, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			trimmed := strings.TrimSpace(part)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			trimmed := strings.TrimSpace(item)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			trimmed := strings.TrimSpace(stringArgFromAny(item))
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	default:
		return nil
	}
}

func toIntArg(raw any) (int, bool) {
	switch typed := raw.(type) {
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	case float32:
		return int(typed), true
	case json.Number:
		value, err := typed.Int64()
		if err != nil {
			return 0, false
		}
		return int(value), true
	case string:
		trimmed := strings.TrimSpace(typed)
		if trimmed == "" {
			return 0, false
		}
		var parsed int
		_, err := fmt.Sscanf(trimmed, "%d", &parsed)
		if err != nil {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func stripSnapshotDiffControlParams(args map[string]any) map[string]any {
	if args == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(args))
	for key, value := range args {
		switch key {
		case "backend", "session", "from", "to", "ignore_selectors", "ignore_roles", "ignore_text_regex", "max_items":
			continue
		default:
			out[key] = value
		}
	}
	return out
}
