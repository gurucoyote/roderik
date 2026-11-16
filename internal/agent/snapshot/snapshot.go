package snapshot

import (
	"encoding/json"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/browserdriver"
)

type Options struct {
	Interactive      bool   `json:"interactive,omitempty"`
	Cursor           bool   `json:"cursor,omitempty"`
	Compact          bool   `json:"compact,omitempty"`
	Depth            int    `json:"depth,omitempty"`
	Selector         string `json:"selector,omitempty"`
	SkipAXEnable     bool   `json:"skip_ax_enable,omitempty"`
	PreferFullAXTree bool   `json:"prefer_full_ax_tree,omitempty"`
	Mode             string `json:"mode,omitempty"`
}

type Ref struct {
	BackendNodeID proto.DOMBackendNodeID `json:"backendNodeId,omitempty"`
	Role          string                 `json:"role,omitempty"`
	Name          string                 `json:"name,omitempty"`
	Selector      string                 `json:"selector,omitempty"`
}

type RefMap map[string]Ref

type Result struct {
	Text string
	Refs RefMap
}

type ProbeItem struct {
	Selector string
	Name     string
}

func ParseOptions(raw json.RawMessage) (Options, error) {
	if len(raw) == 0 {
		return Options{}, nil
	}
	var opts Options
	if err := json.Unmarshal(raw, &opts); err != nil {
		return Options{}, fmt.Errorf("snapshot params: %w", err)
	}
	return opts, nil
}

func Snapshot(page *browserdriver.Page, opts Options) (Result, error) {
	if page == nil {
		return Result{}, fmt.Errorf("snapshot: nil page")
	}
	if !opts.SkipAXEnable {
		enableStart := time.Now()
		log.Printf("[SNAPSHOT] enable accessibility start selector=%q", opts.Selector)
		if err := (proto.AccessibilityEnable{}).Call(page); err != nil {
			log.Printf("[SNAPSHOT] enable accessibility error selector=%q dur=%s err=%v", opts.Selector, time.Since(enableStart), err)
			return Result{}, fmt.Errorf("snapshot: enable accessibility: %w", err)
		}
		log.Printf("[SNAPSHOT] enable accessibility ok selector=%q dur=%s", opts.Selector, time.Since(enableStart))
	}

	tree, err := queryAXTree(page, opts)
	if err != nil {
		return Result{}, fmt.Errorf("snapshot: query ax tree: %w", err)
	}

	result := BuildFromTree(tree, opts)
	if opts.Cursor {
		probes, err := ProbeCursorSelectors(page)
		if err != nil {
			return Result{}, err
		}
		result = AppendProbes(result, probes)
	}
	result = AppendFrameSnapshots(page, result, opts)
	result = AppendDOMTables(page, result)
	return result, nil
}

func queryAXTree(page *browserdriver.Page, opts Options) (*proto.AccessibilityQueryAXTreeResult, error) {
	if opts.Selector != "" {
		selectorStart := time.Now()
		log.Printf("[SNAPSHOT] selector ax query start selector=%q", opts.Selector)
		backendID, err := backendNodeIDForSelector(page, opts.Selector)
		if err != nil {
			log.Printf("[SNAPSHOT] selector ax query backend lookup error selector=%q dur=%s err=%v", opts.Selector, time.Since(selectorStart), err)
			return nil, err
		}
		tree, err := proto.AccessibilityQueryAXTree{BackendNodeID: backendID}.Call(page)
		if err != nil {
			log.Printf("[SNAPSHOT] selector ax query error selector=%q dur=%s err=%v", opts.Selector, time.Since(selectorStart), err)
			return nil, err
		}
		log.Printf("[SNAPSHOT] selector ax query ok selector=%q dur=%s nodes=%d", opts.Selector, time.Since(selectorStart), len(tree.Nodes))
		return tree, nil
	}

	rootStart := time.Now()
	log.Printf("[SNAPSHOT] root ax query start prefer_full=%t", opts.PreferFullAXTree)
	tree, err := fallbackAXTree(
		func() (*proto.AccessibilityQueryAXTreeResult, error) {
			return (proto.AccessibilityQueryAXTree{}).Call(page)
		},
		func() (*proto.AccessibilityGetFullAXTreeResult, error) {
			return (proto.AccessibilityGetFullAXTree{}).Call(page)
		},
		opts.PreferFullAXTree,
	)
	if err == nil && len(tree.Nodes) > 0 {
		log.Printf("[SNAPSHOT] root ax query ok dur=%s nodes=%d", time.Since(rootStart), len(tree.Nodes))
		return tree, nil
	}
	if err == nil && len(tree.Nodes) == 0 {
		err = fmt.Errorf("snapshot: empty accessibility tree")
	}
	if err != nil {
		log.Printf("[SNAPSHOT] root ax query fallback to body dur=%s err=%v", time.Since(rootStart), err)
	} else {
		log.Printf("[SNAPSHOT] root ax query fallback to body dur=%s empty tree", time.Since(rootStart))
	}

	bodyStart := time.Now()
	backendID, selErr := backendNodeIDForSelector(page, "body")
	if selErr != nil {
		log.Printf("[SNAPSHOT] body backend lookup error dur=%s err=%v", time.Since(bodyStart), selErr)
		return nil, err
	}
	bodyTree, bodyErr := proto.AccessibilityQueryAXTree{BackendNodeID: backendID}.Call(page)
	if bodyErr != nil {
		log.Printf("[SNAPSHOT] body ax query error dur=%s err=%v", time.Since(bodyStart), bodyErr)
		return nil, bodyErr
	}
	log.Printf("[SNAPSHOT] body ax query ok dur=%s nodes=%d", time.Since(bodyStart), len(bodyTree.Nodes))
	return bodyTree, nil
}

func fallbackAXTree(
	query func() (*proto.AccessibilityQueryAXTreeResult, error),
	full func() (*proto.AccessibilityGetFullAXTreeResult, error),
	preferFull bool,
) (*proto.AccessibilityQueryAXTreeResult, error) {
	callQuery := func() (*proto.AccessibilityQueryAXTreeResult, error) {
		queryStart := time.Now()
		tree, err := query()
		queryDur := time.Since(queryStart)
		if err != nil {
			log.Printf("[SNAPSHOT] AccessibilityQueryAXTree error dur=%s err=%v", queryDur, err)
			return tree, err
		}
		if len(tree.Nodes) > 0 {
			log.Printf("[SNAPSHOT] AccessibilityQueryAXTree ok dur=%s nodes=%d", queryDur, len(tree.Nodes))
			return tree, nil
		}
		log.Printf("[SNAPSHOT] AccessibilityQueryAXTree empty dur=%s", queryDur)
		return tree, nil
	}
	callFull := func() (*proto.AccessibilityQueryAXTreeResult, error) {
		if full == nil {
			return &proto.AccessibilityQueryAXTreeResult{}, nil
		}
		fullStart := time.Now()
		fullTree, fullErr := full()
		fullDur := time.Since(fullStart)
		if fullErr != nil {
			log.Printf("[SNAPSHOT] AccessibilityGetFullAXTree error dur=%s err=%v", fullDur, fullErr)
			return nil, fullErr
		}
		if len(fullTree.Nodes) == 0 {
			log.Printf("[SNAPSHOT] AccessibilityGetFullAXTree empty dur=%s", fullDur)
			return &proto.AccessibilityQueryAXTreeResult{}, nil
		}
		log.Printf("[SNAPSHOT] AccessibilityGetFullAXTree ok dur=%s nodes=%d", fullDur, len(fullTree.Nodes))
		return &proto.AccessibilityQueryAXTreeResult{Nodes: fullTree.Nodes}, nil
	}

	if preferFull {
		fullTree, fullErr := callFull()
		if fullErr == nil && fullTree != nil && len(fullTree.Nodes) > 0 {
			return fullTree, nil
		}
		if fullErr != nil {
			queryTree, queryErr := callQuery()
			if queryErr != nil {
				return queryTree, fullErr
			}
			return queryTree, nil
		}
		return callQuery()
	}

	queryTree, queryErr := callQuery()
	if queryErr != nil {
		return queryTree, queryErr
	}
	if len(queryTree.Nodes) > 0 || full == nil {
		return queryTree, nil
	}
	fullTree, fullErr := callFull()
	if fullErr != nil || len(fullTree.Nodes) == 0 {
		return queryTree, fullErr
	}
	return fullTree, nil
}

type domTable struct {
	Index int        `json:"index"`
	Rows  [][]string `json:"rows"`
}

func BuildFromTree(tree *proto.AccessibilityQueryAXTreeResult, opts Options) Result {
	if tree == nil || len(tree.Nodes) == 0 {
		return Result{Text: "", Refs: RefMap{}}
	}

	idMap := make(map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode, len(tree.Nodes))
	children := make(map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode)
	for _, node := range tree.Nodes {
		idMap[node.NodeID] = node
		children[node.ParentID] = append(children[node.ParentID], node)
	}

	var rootID proto.AccessibilityAXNodeID
	if nodes := children[proto.AccessibilityAXNodeID("")]; len(nodes) > 0 {
		rootID = nodes[0].NodeID
	} else {
		rootID = tree.Nodes[0].NodeID
	}

	for _, list := range children {
		sort.Slice(list, func(i, j int) bool {
			return list[i].NodeID < list[j].NodeID
		})
	}

	keep := map[proto.AccessibilityAXNodeID]bool{}
	if opts.Interactive || opts.Cursor {
		markInteractive(rootID, children, idMap, keep)
	} else if opts.Mode != "" {
		markByMode(rootID, children, idMap, keep, opts.Mode)
	} else {
		for _, node := range tree.Nodes {
			if !node.Ignored {
				keep[node.NodeID] = true
			}
		}
	}

	refs := RefMap{}
	var sb strings.Builder
	refIndex := 0

	var walk func(node *proto.AccessibilityAXNode, depth int)
	walk = func(node *proto.AccessibilityAXNode, depth int) {
		if node == nil {
			return
		}
		if opts.Depth > 0 && depth > opts.Depth {
			return
		}

		if !node.Ignored && keep[node.NodeID] {
			role := nodeRole(node)
			name := nodeName(node)
			label := formatLabel(role, name, opts.Compact)

			refLabel := ""
			if shouldRef(node) {
				refIndex++
				refLabel = fmt.Sprintf("@e%d", refIndex)
				refs[refLabel] = Ref{BackendNodeID: node.BackendDOMNodeID, Role: role, Name: name}
			}

			indent := strings.Repeat("  ", depth)
			if refLabel != "" {
				fmt.Fprintf(&sb, "%s%s %s\n", indent, refLabel, label)
			} else {
				fmt.Fprintf(&sb, "%s%s\n", indent, label)
			}
		}

		for _, child := range children[node.NodeID] {
			walk(child, depth+1)
		}
	}

	walk(idMap[rootID], 0)

	return Result{Text: strings.TrimRight(sb.String(), "\n"), Refs: refs}
}

func AppendFrameSnapshots(page *browserdriver.Page, result Result, opts Options) Result {
	if page == nil || opts.Selector != "" {
		return result
	}
	tree, err := (proto.PageGetFrameTree{}).Call(page)
	if err != nil || tree == nil || tree.FrameTree == nil {
		return result
	}
	frameIDs := collectFrameIDs(tree.FrameTree)
	if len(frameIDs) == 0 {
		return result
	}

	var sb strings.Builder
	if result.Text != "" {
		sb.WriteString(result.Text)
		sb.WriteString("\n")
	}
	// Track the highest ref index from the main snapshot to avoid duplicate labels.
	maxRefIndex := 0
	for label := range result.Refs {
		var idx int
		if _, err := fmt.Sscanf(label, "@e%d", &idx); err == nil && idx > maxRefIndex {
			maxRefIndex = idx
		}
	}
	for _, frameID := range frameIDs {
		full, err := (proto.AccessibilityGetFullAXTree{FrameID: frameID}).Call(page)
		if err != nil || len(full.Nodes) == 0 {
			continue
		}
		frameResult := BuildFromTree(&proto.AccessibilityQueryAXTreeResult{Nodes: full.Nodes}, opts)
		if strings.TrimSpace(frameResult.Text) == "" {
			continue
		}
		// Renumber frame refs to avoid collisions with main snapshot refs.
		reindexedText := frameResult.Text
		reindexedRefs := RefMap{}
		// Collect old labels and parse their indices.
		type labelWithIndex struct {
			label string
			index int
		}
		var labels []labelWithIndex
		for label := range frameResult.Refs {
			var idx int
			if _, err := fmt.Sscanf(label, "@e%d", &idx); err != nil {
				// Should never happen because labels are generated by BuildFromTree
				continue
			}
			labels = append(labels, labelWithIndex{label, idx})
		}
		// Sort descending by index so that longer numeric labels are replaced first.
		sort.Slice(labels, func(i, j int) bool {
			return labels[i].index > labels[j].index
		})
		for _, item := range labels {
			maxRefIndex++
			newLabel := fmt.Sprintf("@e%d", maxRefIndex)
			reindexedText = strings.ReplaceAll(reindexedText, item.label, newLabel)
			reindexedRefs[newLabel] = frameResult.Refs[item.label]
		}
		// Merge frame refs into main result
		for k, v := range reindexedRefs {
			result.Refs[k] = v
		}
		fmt.Fprintf(&sb, "frame %s\n", frameID)
		for _, line := range strings.Split(reindexedText, "\n") {
			fmt.Fprintf(&sb, "  %s\n", line)
		}
	}
	result.Text = strings.TrimRight(sb.String(), "\n")
	return result
}

func AppendDOMTables(page *browserdriver.Page, result Result) Result {
	if page == nil {
		return result
	}
	if result.Text != "" && strings.Contains(result.Text, "row") {
		return result
	}
	tables, err := fetchDOMTables(page)
	if err != nil {
		if strings.TrimSpace(result.Text) == "" {
			result.Text = fmt.Sprintf("dom-table error: %v", err)
		}
		return result
	}
	if len(tables) == 0 {
		return result
	}
	tableText := formatDOMTables(tables)
	if strings.TrimSpace(tableText) == "" {
		return result
	}
	var sb strings.Builder
	if result.Text != "" {
		sb.WriteString(result.Text)
		sb.WriteString("\n")
	}
	sb.WriteString(tableText)
	result.Text = strings.TrimRight(sb.String(), "\n")
	return result
}

func fetchDOMTables(page *browserdriver.Page) ([]domTable, error) {
	const js = `() => {
		const maxRows = 50;
		const maxCols = 10;
		const maxCell = 120;
		const tables = Array.from(document.querySelectorAll('table'));
		const out = tables.map((t, index) => {
			const rows = Array.from(t.querySelectorAll('tr')).slice(0, maxRows).map(tr => {
				return Array.from(tr.querySelectorAll('th,td')).slice(0, maxCols).map(cell => {
					let text = (cell.innerText || cell.textContent || '').trim().replace(/\s+/g, ' ');
					if (text.length > maxCell) text = text.slice(0, maxCell);
					return text;
				});
			});
			return {index, rows};
		});
		return JSON.stringify(out);
	}`
	res, err := page.Eval(js)
	if err != nil || res == nil {
		return nil, err
	}
	// JS returns JSON.stringify(out) which is a string value.
	// res.Value.String() adds GJSON quoting on top, causing double-quoted
	// JSON that Unmarshal cannot parse. Use Val() to get the raw string.
	var raw string
	switch v := res.Value.Val().(type) {
	case string:
		raw = v
	default:
		// Fallback: some Rod versions return the JSON object directly
		raw = res.Value.String()
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var tables []domTable
	if err := json.Unmarshal([]byte(raw), &tables); err != nil {
		return nil, err
	}
	return tables, nil
}

func formatDOMTables(tables []domTable) string {
	var sb strings.Builder
	for _, table := range tables {
		if len(table.Rows) == 0 {
			continue
		}
		fmt.Fprintf(&sb, "dom-table[%d]\n", table.Index)
		for _, row := range table.Rows {
			if len(row) == 0 {
				continue
			}
			fmt.Fprintf(&sb, "  row: %s\n", strings.Join(row, " | "))
		}
	}
	return strings.TrimRight(sb.String(), "\n")
}

func collectFrameIDs(tree *proto.PageFrameTree) []proto.PageFrameID {
	if tree == nil {
		return nil
	}
	var ids []proto.PageFrameID
	for _, child := range tree.ChildFrames {
		if child != nil && child.Frame != nil {
			ids = append(ids, child.Frame.ID)
		}
		ids = append(ids, collectFrameIDs(child)...)
	}
	return ids
}

func AppendProbes(result Result, probes []ProbeItem) Result {
	if len(probes) == 0 {
		return result
	}
	refs := result.Refs
	if refs == nil {
		refs = RefMap{}
	}
	index := nextRefIndex(refs)
	var sb strings.Builder
	if result.Text != "" {
		sb.WriteString(result.Text)
		sb.WriteString("\n")
	}
	for _, probe := range probes {
		index++
		label := fmt.Sprintf("@e%d", index)
		refs[label] = Ref{Selector: probe.Selector, Role: "cursor", Name: probe.Name}
		name := strings.TrimSpace(probe.Name)
		if name == "" {
			name = probe.Selector
		}
		fmt.Fprintf(&sb, "%s cursor: %s\n", label, name)
	}
	result.Text = strings.TrimRight(sb.String(), "\n")
	result.Refs = refs
	return result
}

func ResolveRef(page *browserdriver.Page, refs RefMap, id string) (*browserdriver.Element, error) {
	ref, ok := refs[id]
	if !ok {
		return nil, fmt.Errorf("unknown ref %q (run snapshot to refresh refs)", id)
	}
	return Resolve(page, ref)
}

func Resolve(page *browserdriver.Page, ref Ref) (*browserdriver.Element, error) {
	if page == nil {
		return nil, fmt.Errorf("resolve: nil page")
	}
	if ref.BackendNodeID != proto.DOMBackendNodeID(0) {
		resolved, err := proto.DOMResolveNode{BackendNodeID: ref.BackendNodeID}.Call(page)
		if err != nil {
			return nil, fmt.Errorf("resolve backend node: %w", err)
		}
		return page.ElementFromObject(resolved.Object)
	}
	if ref.Selector != "" {
		return page.Element(ref.Selector)
	}
	return nil, fmt.Errorf("resolve: ref has no backend node or selector")
}

func backendNodeIDForSelector(page *browserdriver.Page, selector string) (proto.DOMBackendNodeID, error) {
	doc, err := proto.DOMGetDocument{}.Call(page)
	if err != nil {
		return 0, fmt.Errorf("snapshot: get document: %w", err)
	}
	nodeID, err := proto.DOMQuerySelector{NodeID: doc.Root.NodeID, Selector: selector}.Call(page)
	if err != nil {
		return 0, fmt.Errorf("snapshot: query selector: %w", err)
	}
	if nodeID.NodeID == 0 {
		return 0, fmt.Errorf("snapshot: selector not found")
	}
	node, err := proto.DOMDescribeNode{NodeID: nodeID.NodeID}.Call(page)
	if err != nil {
		return 0, fmt.Errorf("snapshot: describe node: %w", err)
	}
	return node.Node.BackendNodeID, nil
}

func nodeRole(node *proto.AccessibilityAXNode) string {
	if node.Role == nil {
		return ""
	}
	return node.Role.Value.String()
}

func nodeName(node *proto.AccessibilityAXNode) string {
	if node.Name == nil {
		return ""
	}
	return strings.TrimSpace(node.Name.Value.String())
}

func formatLabel(role, name string, compact bool) string {
	if compact {
		if name != "" {
			return name
		}
		return role
	}
	if name == "" {
		return role
	}
	if role == "" {
		return name
	}
	return fmt.Sprintf("%s: %s", role, name)
}

func shouldRef(node *proto.AccessibilityAXNode) bool {
	if node.BackendDOMNodeID == proto.DOMBackendNodeID(0) {
		return false
	}
	role := nodeRole(node)
	if role == "" {
		return false
	}
	return isInteractiveRole(role)
}

func isInteractiveRole(role string) bool {
	switch role {
	case "button", "link", "textbox", "combobox", "checkbox", "radio", "listbox", "option", "menuitem", "switch", "tab", "tablist", "menuitemcheckbox", "menuitemradio":
		return true
	default:
		return false
	}
}

func nextRefIndex(refs RefMap) int {
	max := 0
	for key := range refs {
		if strings.HasPrefix(key, "@e") {
			var n int
			if _, err := fmt.Sscanf(key, "@e%d", &n); err == nil {
				if n > max {
					max = n
				}
			}
		}
	}
	return max
}

func markInteractive(root proto.AccessibilityAXNodeID, children map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode, idMap map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode, keep map[proto.AccessibilityAXNodeID]bool) bool {
	var walk func(id proto.AccessibilityAXNodeID) bool
	walk = func(id proto.AccessibilityAXNodeID) bool {
		var interactive bool
		for _, child := range children[id] {
			if walk(child.NodeID) {
				interactive = true
			}
		}
		node := idMap[id]
		if node != nil && isInteractiveRole(nodeRole(node)) {
			interactive = true
		}
		if interactive {
			keep[id] = true
		}
		return interactive
	}
	return walk(root)
}

// ValidModes returns the set of supported semantic snapshot modes.
func ValidModes() []string {
	return []string{"form", "dialog", "navigation", "headings", "visible-only"}
}

// modeRoleSet maps each semantic mode to the set of ARIA roles it includes.
var modeRoleSet = map[string]map[string]bool{
	"form": {
		"form": true, "textbox": true, "combobox": true, "checkbox": true,
		"radio": true, "listbox": true, "option": true, "slider": true,
		"spinbutton": true, "switch": true, "searchbox": true,
		"button": true, "link": true,
	},
	"dialog": {
		"dialog": true, "alertdialog": true, "alert": true,
	},
	"navigation": {
		"navigation": true, "link": true, "menuitem": true,
		"menuitemcheckbox": true, "menuitemradio": true, "tab": true,
		"tablist": true, "menubar": true, "breadcrumb": true,
	},
	"headings": {
		"heading": true,
	},
	"visible-only": {},
}

// markByMode walks the AX tree and marks nodes matching the given semantic mode.
func markByMode(root proto.AccessibilityAXNodeID, children map[proto.AccessibilityAXNodeID][]*proto.AccessibilityAXNode, idMap map[proto.AccessibilityAXNodeID]*proto.AccessibilityAXNode, keep map[proto.AccessibilityAXNodeID]bool, mode string) {
	roleSet, ok := modeRoleSet[mode]
	if !ok {
		for id, node := range idMap {
			if !node.Ignored {
				keep[id] = true
			}
		}
		return
	}

	if mode == "visible-only" {
		for id, node := range idMap {
			if !node.Ignored {
				keep[id] = true
			}
		}
		return
	}

	var walk func(id proto.AccessibilityAXNodeID) bool
	walk = func(id proto.AccessibilityAXNodeID) bool {
		var matched bool
		for _, child := range children[id] {
			if walk(child.NodeID) {
				matched = true
			}
		}
		node := idMap[id]
		if node != nil && roleSet[nodeRole(node)] {
			matched = true
		}
		if matched {
			keep[id] = true
		}
		return matched
	}
	walk(root)
}
