package daemon

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/headlesslab/wand/lib/proto"
	"roderik/internal/agent/protocol"
	"roderik/internal/appdirs"
	"roderik/internal/browserdriver"
)

const (
	networkListDefaultLimit = 20
	networkListMaxLimit     = 1000
)

type pageIdentity struct {
	target  proto.TargetTargetID
	session proto.TargetSessionID
}

type networkResponseInfo struct {
	Status            int
	StatusText        string
	MIMEType          string
	Headers           map[string]string
	EncodedDataLength float64
	FromDiskCache     bool
	FromPrefetchCache bool
	ResponseTimestamp time.Time
}

type networkFinishedInfo struct {
	EncodedDataLength float64
	FinishedTimestamp time.Time
}

type networkFailureInfo struct {
	ErrorText        string
	Canceled         bool
	ResourceType     proto.NetworkResourceType
	BlockedReason    proto.NetworkBlockedReason
	FailureTimestamp time.Time
}

type networkBody struct {
	Data         []byte
	RetrievedAt  time.Time
	FromStream   bool
	OriginalSize int
}

type networkLogEntry struct {
	RequestID        string
	ProtoRequestID   proto.NetworkRequestID
	URL              string
	Method           string
	ResourceType     proto.NetworkResourceType
	DocumentURL      string
	InitiatorType    string
	LoaderID         proto.NetworkLoaderID
	RequestTimestamp time.Time
	Response         *networkResponseInfo
	Finished         *networkFinishedInfo
	Failure          *networkFailureInfo
	Body             *networkBody
}

type networkEventLog struct {
	mu       sync.Mutex
	entries  map[string]*networkLogEntry
	order    []string
	messages []string
}

type networkLogFilter struct {
	MIMESubstrings []string
	Suffixes       []string
	StatusCodes    []int
	TextContains   []string
	Methods        []string
	Domains        []string
	ResourceTypes  []proto.NetworkResourceType
}

func newNetworkEventLog() *networkEventLog {
	return &networkEventLog{
		entries: make(map[string]*networkLogEntry),
	}
}

func cloneHeaders(headers proto.NetworkHeaders) map[string]string {
	if len(headers) == 0 {
		return nil
	}
	out := make(map[string]string, len(headers))
	for key, value := range headers {
		out[key] = fmt.Sprint(value)
	}
	return out
}

func (l *networkEventLog) recordEntry(reqID proto.NetworkRequestID) *networkLogEntry {
	key := string(reqID)
	entry, ok := l.entries[key]
	if !ok {
		entry = &networkLogEntry{RequestID: key, ProtoRequestID: reqID}
		l.entries[key] = entry
		l.order = append(l.order, key)
	}
	return entry
}

func (l *networkEventLog) RecordRequest(e *proto.NetworkRequestWillBeSent) {
	if l == nil || e == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.recordEntry(e.RequestID)
	entry.URL = e.Request.URL
	entry.Method = e.Request.Method
	entry.ResourceType = e.Type
	entry.DocumentURL = e.DocumentURL
	entry.LoaderID = e.LoaderID
	if e.Initiator != nil && e.Initiator.Type != "" {
		entry.InitiatorType = string(e.Initiator.Type)
	}
	entry.RequestTimestamp = time.Now()
}

func (l *networkEventLog) RecordResponse(e *proto.NetworkResponseReceived) {
	if l == nil || e == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.recordEntry(e.RequestID)
	entry.ResourceType = e.Type
	entry.Response = &networkResponseInfo{
		Status:            int(e.Response.Status),
		StatusText:        e.Response.StatusText,
		MIMEType:          e.Response.MIMEType,
		Headers:           cloneHeaders(e.Response.Headers),
		EncodedDataLength: e.Response.EncodedDataLength,
		FromDiskCache:     e.Response.FromDiskCache,
		FromPrefetchCache: e.Response.FromPrefetchCache,
		ResponseTimestamp: time.Now(),
	}
}

func (l *networkEventLog) RecordFinished(e *proto.NetworkLoadingFinished) {
	if l == nil || e == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.recordEntry(e.RequestID)
	entry.Finished = &networkFinishedInfo{
		EncodedDataLength: e.EncodedDataLength,
		FinishedTimestamp: time.Now(),
	}
}

func (l *networkEventLog) RecordFailure(e *proto.NetworkLoadingFailed) {
	if l == nil || e == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.recordEntry(e.RequestID)
	entry.ResourceType = e.Type
	entry.Failure = &networkFailureInfo{
		ErrorText:        e.ErrorText,
		Canceled:         e.Canceled,
		ResourceType:     e.Type,
		BlockedReason:    e.BlockedReason,
		FailureTimestamp: time.Now(),
	}
}

func (l *networkEventLog) StoreBody(reqID proto.NetworkRequestID, data []byte, fromStream bool, originalSize int) {
	if l == nil || reqID == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.recordEntry(reqID)
	entry.Body = &networkBody{
		Data:         append([]byte(nil), data...),
		RetrievedAt:  time.Now(),
		FromStream:   fromStream,
		OriginalSize: originalSize,
	}
}

func (l *networkEventLog) EntryByID(id string) (*networkLogEntry, bool) {
	if l == nil {
		return nil, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[id]
	if !ok || entry == nil {
		return nil, false
	}
	clone := *entry
	if entry.Body != nil {
		bodyCopy := *entry.Body
		bodyCopy.Data = append([]byte(nil), entry.Body.Data...)
		clone.Body = &bodyCopy
	}
	if entry.Response != nil {
		respCopy := *entry.Response
		clone.Response = &respCopy
	}
	if entry.Finished != nil {
		finCopy := *entry.Finished
		clone.Finished = &finCopy
	}
	if entry.Failure != nil {
		failCopy := *entry.Failure
		clone.Failure = &failCopy
	}
	return &clone, true
}

func (l *networkEventLog) Entries() []*networkLogEntry {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	results := make([]*networkLogEntry, 0, len(l.order))
	for _, id := range l.order {
		if entry, ok := l.entries[id]; ok && entry != nil {
			copyEntry := *entry
			if entry.Body != nil {
				bodyCopy := *entry.Body
				bodyCopy.Data = append([]byte(nil), entry.Body.Data...)
				copyEntry.Body = &bodyCopy
			}
			if entry.Response != nil {
				respCopy := *entry.Response
				copyEntry.Response = &respCopy
			}
			if entry.Finished != nil {
				finCopy := *entry.Finished
				copyEntry.Finished = &finCopy
			}
			if entry.Failure != nil {
				failCopy := *entry.Failure
				copyEntry.Failure = &failCopy
			}
			results = append(results, &copyEntry)
		}
	}
	return results
}

func (l *networkEventLog) FilterEntries(filter networkLogFilter) []*networkLogEntry {
	entries := l.Entries()
	if isEmptyNetworkFilter(filter) {
		return entries
	}
	results := make([]*networkLogEntry, 0, len(entries))
	for _, entry := range entries {
		if entry != nil && filter.matches(entry) {
			results = append(results, entry)
		}
	}
	return results
}

func isEmptyNetworkFilter(f networkLogFilter) bool {
	return len(f.MIMESubstrings) == 0 && len(f.Suffixes) == 0 && len(f.StatusCodes) == 0 &&
		len(f.TextContains) == 0 && len(f.Methods) == 0 && len(f.Domains) == 0 && len(f.ResourceTypes) == 0
}

func normalizeStrings(values []string) []string {
	res := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(strings.ToLower(value))
		if trimmed != "" {
			res = append(res, trimmed)
		}
	}
	return res
}

func (f networkLogFilter) matches(entry *networkLogEntry) bool {
	if len(f.Methods) > 0 {
		method := strings.ToLower(entry.Method)
		match := false
		for _, candidate := range f.Methods {
			if method == strings.ToLower(candidate) {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}

	if len(f.ResourceTypes) > 0 {
		match := false
		for _, rt := range f.ResourceTypes {
			if entry.ResourceType == rt {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}

	if len(f.MIMESubstrings) > 0 {
		if entry.Response == nil {
			return false
		}
		mime := strings.ToLower(entry.Response.MIMEType)
		match := false
		for _, sub := range f.MIMESubstrings {
			if strings.Contains(mime, strings.ToLower(sub)) {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}

	if len(f.StatusCodes) > 0 {
		if entry.Response == nil {
			return false
		}
		match := false
		for _, code := range f.StatusCodes {
			if entry.Response.Status == code {
				match = true
				break
			}
		}
		if !match {
			return false
		}
	}

	if len(f.Domains) > 0 || len(f.Suffixes) > 0 || len(f.TextContains) > 0 {
		parsed, err := url.Parse(entry.URL)
		var host, pathStr string
		if err == nil {
			host = strings.ToLower(parsed.Host)
			pathStr = parsed.Path
		} else {
			pathStr = entry.URL
		}

		if len(f.Domains) > 0 {
			match := false
			for _, domain := range f.Domains {
				d := strings.ToLower(domain)
				if host == d || strings.HasSuffix(host, "."+d) {
					match = true
					break
				}
			}
			if !match {
				return false
			}
		}

		if len(f.Suffixes) > 0 {
			name := strings.ToLower(path.Base(pathStr))
			match := false
			for _, suffix := range f.Suffixes {
				if strings.HasSuffix(name, strings.ToLower(suffix)) {
					match = true
					break
				}
			}
			if !match {
				return false
			}
		}

		if len(f.TextContains) > 0 {
			content := strings.ToLower(entry.URL)
			matchAll := true
			for _, text := range f.TextContains {
				if !strings.Contains(content, strings.ToLower(text)) {
					matchAll = false
					break
				}
			}
			if !matchAll {
				return false
			}
		}
	}

	return true
}

func ensurePageNetworkEvents(session *Session, page *browserdriver.Page) error {
	if session == nil || page == nil {
		return nil
	}
	id := pageIdentity{target: page.TargetID, session: page.SessionID}

	session.mu.Lock()
	if session.pageEventReady && session.pageEventID == id {
		session.mu.Unlock()
		return nil
	}
	session.pageEventReady = true
	session.pageEventID = id
	session.mu.Unlock()

	page.EnableDomain(proto.NetworkEnable{})
	page.EnableDomain(proto.DOMEnable{})

	go page.EachEvent(func(e *proto.NetworkRequestWillBeSent) {
		if !isSessionNetworkLoggingEnabled(session) {
			return
		}
		getSessionNetworkLog(session).RecordRequest(e)
	})()
	go page.EachEvent(func(e *proto.NetworkResponseReceived) {
		if !isSessionNetworkLoggingEnabled(session) {
			return
		}
		getSessionNetworkLog(session).RecordResponse(e)
	})()
	go page.EachEvent(func(e *proto.NetworkLoadingFinished) {
		if !isSessionNetworkLoggingEnabled(session) {
			return
		}
		getSessionNetworkLog(session).RecordFinished(e)
	})()
	go page.EachEvent(func(e *proto.NetworkLoadingFailed) {
		if !isSessionNetworkLoggingEnabled(session) {
			return
		}
		getSessionNetworkLog(session).RecordFailure(e)
	})()
	go page.EachEvent(func(e *proto.DOMDocumentUpdated) {
		handleDOMMutationInvalidation(session)
	})()
	go page.EachEvent(func(e *proto.DOMChildNodeInserted) {
		handleDOMMutationInvalidation(session)
	})()
	go page.EachEvent(func(e *proto.DOMChildNodeRemoved) {
		handleDOMMutationInvalidation(session)
	})()
	// Attribut- und Textaenderungen setzen die Refs NICHT zurueck: sie aendern weder
	// die Identitaet des Knotens (der Ref zeigt auf eine backendNodeId) noch seine
	// Position - die wird beim Klick frisch ueber DOM.getBoxModel geholt. Auf
	// Live-Seiten (Messenger: Zeitstempel, aria-labels, Zaehler) feuern diese Events
	// im Sekundentakt; mit Invalidation war jeder Snapshot sofort wertlos
	// ("refs are invalid" direkt nach `snapshot -i`). Strukturelle Aenderungen
	// (Dokument, Knoten eingefuegt/entfernt) invalidieren weiterhin.

	return nil
}

func handleDOMMutationInvalidation(session *Session) {
	clearRefs(session)
}

func getSessionNetworkLog(session *Session) *networkEventLog {
	if session == nil {
		return nil
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	if session.NetworkLog == nil {
		session.NetworkLog = newNetworkEventLog()
	}
	return session.NetworkLog
}

func isSessionNetworkLoggingEnabled(session *Session) bool {
	if session == nil {
		return false
	}
	session.mu.Lock()
	defer session.mu.Unlock()
	return session.NetworkLoggingEnabled
}

func handleNetworkList(req protocol.Request, session *Session) protocol.Response {
	if session == nil {
		return errorResponse(req.ID, errors.New("network-list: missing session"))
	}
	args := decodeParamsMap(req.Params)
	filter, err := networkFilterFromArgs(args)
	if err != nil {
		return errorResponse(req.ID, err)
	}
	entries := getSessionNetworkLog(session).FilterEntries(filter)
	total := len(entries)

	limit := networkListDefaultLimit
	if raw, ok := args["limit"]; ok {
		value, okInt := toInt(raw)
		if !okInt {
			return errorResponse(req.ID, fmt.Errorf("network-list: limit must be an integer"))
		}
		if value < 0 {
			return errorResponse(req.ID, fmt.Errorf("network-list: limit must be non-negative"))
		}
		if value > 0 {
			limit = value
		}
	}
	if limit > networkListMaxLimit {
		limit = networkListMaxLimit
	}

	tail := true
	if raw, ok := args["tail"]; ok {
		value, okBool := toBool(raw)
		if !okBool {
			return errorResponse(req.ID, fmt.Errorf("network-list: tail must be boolean"))
		}
		tail = value
	}

	offset := 0
	if !tail {
		if raw, ok := args["offset"]; ok {
			value, okInt := toInt(raw)
			if !okInt {
				return errorResponse(req.ID, fmt.Errorf("network-list: offset must be an integer"))
			}
			if value < 0 {
				return errorResponse(req.ID, fmt.Errorf("network-list: offset must be non-negative"))
			}
			offset = value
		}
	}

	start := offset
	window := entries
	if tail {
		if limit <= 0 || limit > total {
			start = 0
		} else {
			start = total - limit
			if start < 0 {
				start = 0
			}
		}
		window = entries[start:]
		if limit > 0 && len(window) > limit {
			window = window[len(window)-limit:]
		}
	} else {
		if offset > total {
			offset = total
		}
		start = offset
		window = entries[offset:]
		if limit > 0 && len(window) > limit {
			window = window[:limit]
		}
	}

	summaries := make([]map[string]any, 0, len(window))
	for _, entry := range window {
		summaries = append(summaries, summarizeNetworkEntry(entry))
	}

	return successResponseWithRefs(req.ID, session, map[string]any{
		"total":    total,
		"offset":   start,
		"limit":    limit,
		"returned": len(summaries),
		"tail":     tail,
		"has_more": func() bool {
			if tail {
				return start > 0
			}
			return start+len(summaries) < total
		}(),
		"entries": summaries,
	})
}

func handleNetworkSave(req protocol.Request, session *Session) protocol.Response {
	if session == nil {
		return errorResponse(req.ID, errors.New("network-save: missing session"))
	}
	args := decodeParamsMap(req.Params)
	requestID := strings.TrimSpace(stringFromAny(args["request_id"]))
	if requestID == "" {
		return errorResponse(req.ID, fmt.Errorf("network-save: request_id is required"))
	}

	entry, ok := getSessionNetworkLog(session).EntryByID(requestID)
	if !ok || entry == nil {
		return errorResponse(req.ID, fmt.Errorf("network-save: request %s not found", requestID))
	}

	body, err := retrieveNetworkBody(session, entry)
	if err != nil {
		return errorResponse(req.ID, err)
	}

	mode := strings.ToLower(strings.TrimSpace(stringFromAny(args["return"])))
	if mode == "" {
		mode = "file"
	}

	contentType := ""
	if entry.Response != nil {
		contentType = entry.Response.MIMEType
	}
	switch mode {
	case "binary":
		return successResponseWithRefs(req.ID, session, map[string]any{
			"request_id":     requestID,
			"bytes":          len(body),
			"content_type":   contentType,
			"content_base64": base64.StdEncoding.EncodeToString(body),
			"text":           fmt.Sprintf("retrieved %d bytes for %s", len(body), entry.URL),
			"mode":           "binary",
		})
	case "file", "save":
		saveDir := strings.TrimSpace(stringFromAny(args["save_dir"]))
		if saveDir == "" {
			if dir, err := appdirs.DownloadsDir(); err == nil {
				saveDir = dir
			} else {
				saveDir = "."
			}
		}
		if err := appdirs.EnsureDir(saveDir); err != nil {
			return errorResponse(req.ID, fmt.Errorf("network-save: create directory: %w", err))
		}
		filename := strings.TrimSpace(stringFromAny(args["filename"]))
		if filename == "" {
			filename = suggestedNetworkFilename(entry)
			filename = applyFilenameDecorators(filename, args)
		}
		fullPath := filepath.Join(saveDir, filename)
		used := make(map[string]int)
		fullPath = filepath.Join(saveDir, ensureUniqueFilename(saveDir, filepath.Base(fullPath), used))
		if err := os.WriteFile(fullPath, body, 0o644); err != nil {
			return errorResponse(req.ID, fmt.Errorf("network-save: write file: %w", err))
		}
		return successResponseWithRefs(req.ID, session, map[string]any{
			"request_id":   requestID,
			"bytes":        len(body),
			"content_type": contentType,
			"file_path":    fullPath,
			"text":         fmt.Sprintf("saved %d bytes to %s", len(body), fullPath),
			"mode":         "file",
		})
	default:
		return errorResponse(req.ID, fmt.Errorf("network-save: unsupported return mode %q", mode))
	}
}

func applyFilenameDecorators(filename string, args map[string]any) string {
	base := strings.TrimSpace(filename)
	if base == "" {
		base = "resource.bin"
	}
	ext := filepath.Ext(base)
	name := strings.TrimSuffix(base, ext)

	prefix := strings.TrimSpace(stringFromAny(args["filename_prefix"]))
	suffix := strings.TrimSpace(stringFromAny(args["filename_suffix"]))
	if prefix != "" {
		name = sanitizeFilename(prefix) + "_" + name
	}
	if suffix != "" {
		name = name + "_" + sanitizeFilename(suffix)
	}

	includeTimestamp := false
	if raw, ok := args["filename_timestamp"]; ok {
		if parsed, ok := toBool(raw); ok {
			includeTimestamp = parsed
		}
	}
	if includeTimestamp {
		format := strings.TrimSpace(stringFromAny(args["timestamp_format"]))
		if format == "" {
			format = "2006-01-02_150405"
		}
		name = name + "_" + time.Now().Format(format)
	}

	name = sanitizeFilename(name)
	if name == "" {
		name = "resource"
	}
	return name + ext
}

func handleNetworkSetLogging(req protocol.Request, session *Session) protocol.Response {
	if session == nil {
		return errorResponse(req.ID, errors.New("network-set-logging: missing session"))
	}
	args := decodeParamsMap(req.Params)

	changed := false
	if raw, ok := args["enabled"]; ok {
		enabled, okBool := toBool(raw)
		if !okBool {
			return errorResponse(req.ID, fmt.Errorf("network-set-logging: enabled must be boolean"))
		}
		session.mu.Lock()
		prev := session.NetworkLoggingEnabled
		session.NetworkLoggingEnabled = enabled
		changed = prev != enabled
		session.mu.Unlock()
	}

	session.mu.Lock()
	enabled := session.NetworkLoggingEnabled
	session.mu.Unlock()
	return successResponseWithRefs(req.ID, session, map[string]any{
		"enabled": enabled,
		"changed": changed,
		"message": fmt.Sprintf("network logging enabled: %t", enabled),
	})
}

func decodeParamsMap(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func retrieveNetworkBody(session *Session, entry *networkLogEntry) ([]byte, error) {
	if entry == nil {
		return nil, fmt.Errorf("network-save: entry is nil")
	}
	if entry.Body != nil {
		return append([]byte(nil), entry.Body.Data...), nil
	}
	if entry.ProtoRequestID == "" {
		return nil, fmt.Errorf("network-save: entry missing request id")
	}

	session.mu.Lock()
	page := session.Page
	logRef := session.NetworkLog
	session.mu.Unlock()
	if page == nil {
		return nil, fmt.Errorf("network-save: no active page to retrieve response body")
	}

	res, err := proto.NetworkGetResponseBody{RequestID: entry.ProtoRequestID}.Call(page)
	if err != nil {
		return nil, fmt.Errorf("network-save: get response body: %w", err)
	}
	data := []byte(res.Body)
	if res.Base64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(res.Body)
		if err != nil {
			return nil, fmt.Errorf("network-save: decode base64 body: %w", err)
		}
		data = decoded
	}
	if logRef != nil {
		logRef.StoreBody(entry.ProtoRequestID, data, false, len(data))
	}
	return append([]byte(nil), data...), nil
}

func summarizeNetworkEntry(entry *networkLogEntry) map[string]any {
	result := map[string]any{
		"request_id":    entry.RequestID,
		"url":           entry.URL,
		"method":        entry.Method,
		"resource_type": string(entry.ResourceType),
		"has_body":      entry.Response != nil,
	}
	if entry.Response != nil {
		result["status"] = entry.Response.Status
		result["mime_type"] = entry.Response.MIMEType
	}
	if entry.Failure != nil {
		result["failure"] = entry.Failure.ErrorText
		result["canceled"] = entry.Failure.Canceled
	}
	if entry.Body != nil {
		result["has_body"] = true
		result["retrieved"] = true
	}
	return result
}

func networkFilterFromArgs(args map[string]any) (networkLogFilter, error) {
	filter := networkLogFilter{
		MIMESubstrings: normalizeStrings(extractStringSlice(args, "mime")),
		Suffixes:       normalizeStrings(extractStringSlice(args, "suffix")),
		TextContains:   normalizeStrings(extractStringSlice(args, "contains")),
		Methods:        normalizeStrings(extractStringSlice(args, "method")),
		Domains:        normalizeStrings(extractStringSlice(args, "domain")),
		StatusCodes:    extractIntSlice(args, "status"),
	}
	if types := extractStringSlice(args, "type"); len(types) > 0 {
		resourceTypes, err := parseResourceTypes(types)
		if err != nil {
			return networkLogFilter{}, err
		}
		filter.ResourceTypes = resourceTypes
	}
	return filter, nil
}

func extractStringSlice(args map[string]any, key string) []string {
	val, ok := args[key]
	if !ok {
		return nil
	}
	switch typed := val.(type) {
	case string:
		if strings.TrimSpace(typed) == "" {
			return nil
		}
		parts := strings.Split(typed, ",")
		out := make([]string, 0, len(parts))
		for _, part := range parts {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	case []string:
		return typed
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func extractIntSlice(args map[string]any, key string) []int {
	val, ok := args[key]
	if !ok {
		return nil
	}
	switch typed := val.(type) {
	case []int:
		return typed
	case []any:
		out := make([]int, 0, len(typed))
		for _, item := range typed {
			if parsed, ok := toInt(item); ok {
				out = append(out, parsed)
			}
		}
		return out
	default:
		if parsed, ok := toInt(typed); ok {
			return []int{parsed}
		}
		return nil
	}
}

func toInt(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	case float32:
		return int(typed), true
	case string:
		if trimmed := strings.TrimSpace(typed); trimmed != "" {
			parsed, err := strconv.Atoi(trimmed)
			if err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

func toBool(value any) (bool, bool) {
	switch typed := value.(type) {
	case bool:
		return typed, true
	case string:
		switch strings.ToLower(strings.TrimSpace(typed)) {
		case "true", "1", "yes", "on", "enabled":
			return true, true
		case "false", "0", "no", "off", "disabled":
			return false, true
		}
	case float64:
		return typed != 0, true
	case float32:
		return typed != 0, true
	case int:
		return typed != 0, true
	case int32:
		return typed != 0, true
	case int64:
		return typed != 0, true
	}
	return false, false
}

func parseResourceTypes(values []string) ([]proto.NetworkResourceType, error) {
	if len(values) == 0 {
		return nil, nil
	}
	var out []proto.NetworkResourceType
	for _, raw := range values {
		if rt, ok := normalizeResourceType(raw); ok {
			out = append(out, rt)
			continue
		}
		return nil, fmt.Errorf("unknown resource type: %s", strings.TrimSpace(raw))
	}
	return out, nil
}

func normalizeResourceType(raw string) (proto.NetworkResourceType, bool) {
	lookup := map[string]proto.NetworkResourceType{
		"document":           proto.NetworkResourceTypeDocument,
		"stylesheet":         proto.NetworkResourceTypeStylesheet,
		"style":              proto.NetworkResourceTypeStylesheet,
		"image":              proto.NetworkResourceTypeImage,
		"media":              proto.NetworkResourceTypeMedia,
		"font":               proto.NetworkResourceTypeFont,
		"script":             proto.NetworkResourceTypeScript,
		"texttrack":          proto.NetworkResourceTypeTextTrack,
		"xhr":                proto.NetworkResourceTypeXHR,
		"fetch":              proto.NetworkResourceTypeFetch,
		"prefetch":           proto.NetworkResourceTypePrefetch,
		"eventsource":        proto.NetworkResourceTypeEventSource,
		"websocket":          proto.NetworkResourceTypeWebSocket,
		"manifest":           proto.NetworkResourceTypeManifest,
		"signedexchange":     proto.NetworkResourceTypeSignedExchange,
		"ping":               proto.NetworkResourceTypePing,
		"cspviolationreport": proto.NetworkResourceTypeCSPViolationReport,
		"preflight":          proto.NetworkResourceTypePreflight,
		"other":              proto.NetworkResourceTypeOther,
	}
	key := strings.ToLower(strings.TrimSpace(raw))
	key = strings.ReplaceAll(key, " ", "")
	rt, ok := lookup[key]
	return rt, ok
}

func suggestedNetworkFilename(entry *networkLogEntry) string {
	if entry == nil {
		return "resource.bin"
	}
	base := ""
	if parsed, err := url.Parse(entry.URL); err == nil {
		base = strings.TrimSpace(path.Base(parsed.Path))
	}
	if base == "" || base == "." || base == "/" {
		safeID := strings.ReplaceAll(entry.RequestID, ".", "_")
		base = strings.ToLower(entry.Method) + "_" + safeID
	}
	base = sanitizeFilename(base)
	if filepath.Ext(base) == "" {
		if entry.Response != nil {
			if ext := extensionForMIME(entry.Response.MIMEType); ext != "" {
				base += "." + ext
			}
		}
	}
	if base == "" {
		base = "resource.bin"
	}
	return base
}

func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", "\"", "_",
		"/", "_", "\\", "_", "|", "_", "?", "_", "*", "_",
	)
	clean := strings.TrimSpace(replacer.Replace(name))
	if clean == "" {
		return "resource"
	}
	return clean
}

func ensureUniqueFilename(dir, base string, used map[string]int) string {
	baseName := strings.TrimSuffix(base, filepath.Ext(base))
	ext := filepath.Ext(base)
	if baseName == "" {
		baseName = "resource"
	}
	counter := used[base]
	for {
		name := base
		if counter > 0 {
			name = fmt.Sprintf("%s_%d%s", baseName, counter, ext)
		}
		full := filepath.Join(dir, name)
		if _, err := os.Stat(full); errors.Is(err, os.ErrNotExist) {
			used[base] = counter + 1
			return name
		}
		counter++
	}
}

func extensionForMIME(mime string) string {
	lower := strings.ToLower(strings.TrimSpace(mime))
	switch {
	case strings.Contains(lower, "json"):
		return "json"
	case strings.Contains(lower, "html"):
		return "html"
	case strings.Contains(lower, "javascript"):
		return "js"
	case strings.Contains(lower, "css"):
		return "css"
	case strings.Contains(lower, "png"):
		return "png"
	case strings.Contains(lower, "jpeg"), strings.Contains(lower, "jpg"):
		return "jpg"
	case strings.Contains(lower, "gif"):
		return "gif"
	case strings.Contains(lower, "svg"):
		return "svg"
	case strings.Contains(lower, "pdf"):
		return "pdf"
	case strings.Contains(lower, "mp3"), strings.Contains(lower, "mpeg"):
		return "mp3"
	case strings.Contains(lower, "wav"):
		return "wav"
	case strings.Contains(lower, "mp4"):
		return "mp4"
	case strings.Contains(lower, "ogg"):
		return "ogg"
	case strings.Contains(lower, "zip"):
		return "zip"
	case strings.Contains(lower, "plain"), strings.Contains(lower, "text"):
		return "txt"
	default:
		return ""
	}
}

func stringFromAny(value any) string {
	if str, ok := value.(string); ok {
		return str
	}
	return ""
}
