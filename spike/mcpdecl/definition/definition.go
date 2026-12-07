// Package definition loads and validates MCPServerDefinition v1alpha1.
package definition

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/canon"
	"github.com/mctlhq/mctl-telegram/spike/mcpdecl/schema"
)

// Closed set of load refusal rules.
const (
	RuleUnknownKey             = "unknown_key"
	RuleMissingKey             = "missing_key"
	RuleInvalidType            = "invalid_type"
	RuleInvalidValue           = "invalid_value"
	RuleNetworkTarget          = "network_target"
	RuleFetchableURL           = "fetchable_url"
	RuleDuplicateToolID        = "duplicate_tool_id"
	RuleEffectNotRead          = "effect_not_read"
	RuleOutputSchemaMissing    = "output_schema_missing"
	RuleSchemaOutsideSubset    = schema.RuleOutsideSubset
	RuleSelectorUnknownOp      = "selector_unknown_op"
	RuleSelectorExpression     = "selector_expression"
	RuleSelectorMissingCollect = "selector_missing_collection"
	RuleSelectorMissingField   = "selector_missing_field"
	RuleLimitMissing           = "limit_missing"
	RuleLimitOutOfRange        = "limit_out_of_range"
	RuleOnOversizeNotRefuse    = "on_oversize_not_refuse"
	RuleRevisionSelfReference  = "revision_self_reference"
	RuleContentDigestMismatch  = "content_digest_mismatch"
	RuleCompilerInputMismatch  = "compiler_input_digest_mismatch"
	RuleRevisionDigestMismatch = "revision_digest_mismatch"
	RuleSnapshotUnreadable     = "snapshot_unreadable"
	RuleDefinitionUnreadable   = "definition_unreadable"
	APIVersion                 = "mcpdecl.mctl.ai/v1alpha1"
	Kind                       = "MCPServerDefinition"
)

// LoadError names the refused rule and a JSON pointer, never a value.
type LoadError struct {
	Rule string
	Path string
}

func (e *LoadError) Error() string { return "definition refused: " + e.Rule + " at " + e.Path }

func refuse(rule, path string) error { return &LoadError{Rule: rule, Path: path} }

// Limits are the six required endpoint limits.
type Limits struct {
	MaxRequestBytes    int
	MaxConcurrentCalls int
	CallTimeout        time.Duration
	MaxResponseBytes   int
	MaxItemsPerPage    int
}

// Tool is one compiled read-only tool.
type Tool struct {
	ID          string
	Description string
	InputRaw    json.RawMessage // JCS bytes of the definition's inputSchema
	OutputRaw   json.RawMessage // JCS bytes of the definition's outputSchema
	Input       *schema.Schema
	Output      *schema.Schema
	Op          string // "list" or "getByKey"
	Collection  string
	Key, Arg    string
	Fields      []string
	PageSize    int
}

// Revision is an immutable, verified definition revision.
type Revision struct {
	Tenant      string
	Endpoint    string
	Digest      string
	Limits      Limits
	Tools       []*Tool
	Collections map[string][]map[string]any
}

// Tool returns the declared tool with the given id.
func (r *Revision) Tool(id string) (*Tool, bool) {
	for _, t := range r.Tools {
		if t.ID == id {
			return t, true
		}
	}
	return nil, false
}

var (
	nameRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	toolIDRe   = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
	identRe    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	timeoutRe  = regexp.MustCompile(`^([1-9][0-9]*)(ms|s)$`)
	digestRe   = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	schemeRe   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)
	fileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
)

func ptr(path, seg string) string {
	seg = strings.ReplaceAll(strings.ReplaceAll(seg, "~", "~0"), "/", "~1")
	return path + "/" + seg
}

// Load reads definition.yaml in dir and the snapshot it names, validates the
// closed v1alpha1 contract and the three digests. expectedRevision comes from
// the reviewed route table, never from the artifact.
func Load(dir, expectedRevision string) (*Revision, error) {
	defBytes, err := os.ReadFile(filepath.Join(dir, "definition.yaml"))
	if err != nil {
		return nil, refuse(RuleDefinitionUnreadable, "")
	}
	def, err := canon.DecodeYAML(defBytes)
	if err != nil {
		var ce *canon.Error
		if errors.As(err, &ce) {
			return nil, refuse(ce.Rule, ce.Path)
		}
		return nil, refuse(RuleDefinitionUnreadable, "")
	}
	root, ok := def.(map[string]any)
	if !ok {
		return nil, refuse(RuleInvalidType, "")
	}
	if p, bad := findSelfReference(root, expectedRevision, ""); bad {
		return nil, refuse(RuleRevisionSelfReference, p)
	}
	if p, rule, bad := findNetwork(root, "", false); bad {
		return nil, refuse(rule, p)
	}
	rev, snapName, err := build(root)
	if err != nil {
		return nil, err
	}
	snapBytes, err := os.ReadFile(filepath.Join(dir, snapName))
	if err != nil {
		return nil, refuse(RuleSnapshotUnreadable, "/spec/content/snapshot")
	}
	snap, err := canon.DecodeJSON(snapBytes)
	if err != nil {
		var ce *canon.Error
		if errors.As(err, &ce) {
			return nil, refuse(ce.Rule, "/spec/content/snapshot"+ce.Path)
		}
		return nil, refuse(RuleSnapshotUnreadable, "/spec/content/snapshot")
	}
	snapMap, ok := snap.(map[string]any)
	if !ok {
		return nil, refuse(RuleInvalidType, "/spec/content/snapshot")
	}
	rev.Collections = map[string][]map[string]any{}
	for name, raw := range snapMap {
		arr, ok := raw.([]any)
		if !ok {
			continue
		}
		items := make([]map[string]any, 0, len(arr))
		isObjects := true
		for _, e := range arr {
			m, ok := e.(map[string]any)
			if !ok {
				isObjects = false
				break
			}
			items = append(items, m)
		}
		if isObjects {
			rev.Collections[name] = items
		}
	}
	for i, t := range rev.Tools {
		if err := checkSelector(t, rev.Collections, ptr(ptr("/spec/tools", strconv.Itoa(i)), "source")); err != nil {
			return nil, err
		}
		if t.Op == "list" {
			t.PageSize = rev.Limits.MaxItemsPerPage
			if m := t.Output.Property2("items").MaxItems(); m < t.PageSize {
				t.PageSize = m
			}
			// A zero page returns no items and a cursor for the same offset,
			// so a client that pages to the end never terminates.
			if t.PageSize < 1 {
				return nil, refuse(RuleLimitOutOfRange, ptr(ptr(ptr(ptr(ptr("/spec/tools", strconv.Itoa(i)), "outputSchema"), "properties"), "items"), "maxItems"))
			}
		}
	}
	// Digest rules last, after the structure is valid.
	contentDigest, err := canon.DigestOf(snap)
	if err != nil {
		return nil, refuse(RuleSnapshotUnreadable, "/spec/content/snapshot")
	}
	spec := root["spec"].(map[string]any)
	if contentDigest != spec["content"].(map[string]any)["digest"] {
		return nil, refuse(RuleContentDigestMismatch, "/spec/content/digest")
	}
	stripped := make(map[string]any, len(root))
	for k, v := range root {
		if k != "provenance" {
			stripped[k] = v
		}
	}
	ci, err := canon.DigestOf(stripped)
	if err != nil {
		return nil, refuse(RuleInvalidType, "")
	}
	if ci != root["provenance"].(map[string]any)["compilerInputDigest"] {
		return nil, refuse(RuleCompilerInputMismatch, "/provenance/compilerInputDigest")
	}
	revDigest, err := canon.DigestOf(root)
	if err != nil {
		return nil, refuse(RuleInvalidType, "")
	}
	if revDigest != expectedRevision {
		return nil, refuse(RuleRevisionDigestMismatch, "")
	}
	rev.Digest = revDigest
	return rev, nil
}

func findSelfReference(v any, expected, path string) (string, bool) {
	switch x := v.(type) {
	case map[string]any:
		keys := sortedKeys(x)
		for _, k := range keys {
			if k == "revision" || k == "revisionDigest" {
				return ptr(path, k), true
			}
			if p, bad := findSelfReference(x[k], expected, ptr(path, k)); bad {
				return p, true
			}
		}
	case []any:
		for i, e := range x {
			if p, bad := findSelfReference(e, expected, ptr(path, strconv.Itoa(i))); bad {
				return p, true
			}
		}
	case string:
		if expected != "" && x == expected {
			return path, true
		}
	}
	return "", false
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// findNetwork refuses a targets member, a non-static source kind and any
// URI-scheme string outside spec.endpoint.resource and aliases.
func findNetwork(v any, path string, underSpec bool) (string, string, bool) {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(x) {
			p := ptr(path, k)
			if k == "targets" && (underSpec || path == "/spec") {
				return p, RuleNetworkTarget, true
			}
			if k == "source" && strings.HasPrefix(path, "/spec/tools/") {
				if sm, ok := x[k].(map[string]any); ok {
					if kind, present := sm["kind"]; present && kind != "static" {
						return ptr(p, "kind"), RuleNetworkTarget, true
					}
				}
			}
			if p2, r, bad := findNetwork(x[k], p, underSpec || k == "spec"); bad {
				return p2, r, true
			}
		}
	case []any:
		for i, e := range x {
			if p, r, bad := findNetwork(e, ptr(path, strconv.Itoa(i)), underSpec); bad {
				return p, r, true
			}
		}
	case string:
		if schemeRe.MatchString(x) && !urlAllowed(path) {
			return path, RuleFetchableURL, true
		}
	}
	return "", "", false
}

func urlAllowed(path string) bool {
	if path == "/spec/endpoint/resource" || path == "/spec/content/digest" || path == "/provenance/compilerInputDigest" {
		return true
	}
	return strings.HasPrefix(path, "/spec/endpoint/aliases/")
}

type obj struct {
	m    map[string]any
	path string
}

func asObj(v any, path string) (obj, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return obj{}, refuse(RuleInvalidType, path)
	}
	return obj{m, path}, nil
}

func (o obj) closed(allowed ...string) error {
	set := map[string]bool{}
	for _, a := range allowed {
		set[a] = true
	}
	for _, k := range sortedKeys(o.m) {
		if !set[k] {
			return refuse(RuleUnknownKey, ptr(o.path, k))
		}
	}
	return nil
}

func (o obj) child(key string) (any, error) {
	v, ok := o.m[key]
	if !ok {
		return nil, refuse(RuleMissingKey, ptr(o.path, key))
	}
	return v, nil
}

func (o obj) str(key string, re *regexp.Regexp) (string, error) {
	v, err := o.child(key)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok {
		return "", refuse(RuleInvalidType, ptr(o.path, key))
	}
	if re != nil && !re.MatchString(s) {
		return "", refuse(RuleInvalidValue, ptr(o.path, key))
	}
	return s, nil
}

func (o obj) sub(key string) (obj, error) {
	v, err := o.child(key)
	if err != nil {
		return obj{}, err
	}
	return asObj(v, ptr(o.path, key))
}

func build(root map[string]any) (*Revision, string, error) {
	top := obj{root, ""}
	if err := top.closed("apiVersion", "kind", "metadata", "spec", "provenance"); err != nil {
		return nil, "", err
	}
	if v, err := top.str("apiVersion", nil); err != nil {
		return nil, "", err
	} else if v != APIVersion {
		return nil, "", refuse(RuleInvalidValue, "/apiVersion")
	}
	if v, err := top.str("kind", nil); err != nil {
		return nil, "", err
	} else if v != Kind {
		return nil, "", refuse(RuleInvalidValue, "/kind")
	}
	rev := &Revision{}
	meta, err := top.sub("metadata")
	if err != nil {
		return nil, "", err
	}
	if err := meta.closed("tenant", "endpoint"); err != nil {
		return nil, "", err
	}
	if rev.Tenant, err = meta.str("tenant", nameRe); err != nil {
		return nil, "", err
	}
	if rev.Endpoint, err = meta.str("endpoint", nameRe); err != nil {
		return nil, "", err
	}
	spec, err := top.sub("spec")
	if err != nil {
		return nil, "", err
	}
	if err := spec.closed("endpoint", "auth", "content", "limits", "tools"); err != nil {
		return nil, "", err
	}
	if err := buildEndpoint(spec); err != nil {
		return nil, "", err
	}
	auth, err := spec.sub("auth")
	if err != nil {
		return nil, "", err
	}
	if err := auth.closed("mode"); err != nil {
		return nil, "", err
	}
	if m, err := auth.str("mode", nil); err != nil {
		return nil, "", err
	} else if m != "anonymous" {
		return nil, "", refuse(RuleInvalidValue, "/spec/auth/mode")
	}
	content, err := spec.sub("content")
	if err != nil {
		return nil, "", err
	}
	if err := content.closed("snapshot", "digest", "approvedBy", "sourceRef"); err != nil {
		return nil, "", err
	}
	snapName, err := content.str("snapshot", fileNameRe)
	if err != nil {
		return nil, "", err
	}
	if strings.Contains(snapName, "..") {
		return nil, "", refuse(RuleInvalidValue, "/spec/content/snapshot")
	}
	if _, err := content.str("digest", digestRe); err != nil {
		return nil, "", err
	}
	if _, err := content.str("approvedBy", nil); err != nil {
		return nil, "", err
	}
	if ref, err := content.str("sourceRef", nil); err != nil {
		return nil, "", err
	} else if strings.HasPrefix(ref, "/") || strings.Contains(ref, "..") {
		return nil, "", refuse(RuleInvalidValue, "/spec/content/sourceRef")
	}
	if rev.Limits, err = buildLimits(spec); err != nil {
		return nil, "", err
	}
	if rev.Tools, err = buildTools(spec); err != nil {
		return nil, "", err
	}
	prov, err := top.sub("provenance")
	if err != nil {
		return nil, "", err
	}
	if err := prov.closed("compiler", "compilerInputDigest", "reviewedIn"); err != nil {
		return nil, "", err
	}
	if _, err := prov.str("compiler", nil); err != nil {
		return nil, "", err
	}
	if _, err := prov.str("compilerInputDigest", digestRe); err != nil {
		return nil, "", err
	}
	if _, err := prov.str("reviewedIn", nil); err != nil {
		return nil, "", err
	}
	return rev, snapName, nil
}

func buildEndpoint(spec obj) error {
	ep, err := spec.sub("endpoint")
	if err != nil {
		return err
	}
	if err := ep.closed("resource", "aliases"); err != nil {
		return err
	}
	httpsRe := regexp.MustCompile(`^https://[^\s/?#]+(/[^\s?#]*)?$`)
	if _, err := ep.str("resource", httpsRe); err != nil {
		return err
	}
	raw, ok := ep.m["aliases"]
	if !ok {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return refuse(RuleInvalidType, "/spec/endpoint/aliases")
	}
	for i, a := range list {
		s, ok := a.(string)
		if !ok {
			return refuse(RuleInvalidType, ptr("/spec/endpoint/aliases", strconv.Itoa(i)))
		}
		if !httpsRe.MatchString(s) {
			return refuse(RuleInvalidValue, ptr("/spec/endpoint/aliases", strconv.Itoa(i)))
		}
	}
	return nil
}

func buildLimits(spec obj) (Limits, error) {
	var l Limits
	lim, err := spec.sub("limits")
	if err != nil {
		return l, err
	}
	if err := lim.closed("maxRequestBytes", "maxConcurrentCalls", "callTimeout", "maxResponseBytes", "onOversize", "maxItemsPerPage"); err != nil {
		return l, err
	}
	for _, k := range []string{"maxRequestBytes", "maxConcurrentCalls", "callTimeout", "maxResponseBytes", "onOversize", "maxItemsPerPage"} {
		if _, ok := lim.m[k]; !ok {
			return l, refuse(RuleLimitMissing, ptr(lim.path, k))
		}
	}
	intLimit := func(key string, lo, hi int) (int, error) {
		f, ok := lim.m[key].(float64)
		if !ok || f != float64(int(f)) || int(f) < lo || int(f) > hi {
			return 0, refuse(RuleLimitOutOfRange, ptr(lim.path, key))
		}
		return int(f), nil
	}
	if l.MaxRequestBytes, err = intLimit("maxRequestBytes", 256, 1048576); err != nil {
		return l, err
	}
	if l.MaxConcurrentCalls, err = intLimit("maxConcurrentCalls", 1, 64); err != nil {
		return l, err
	}
	if l.MaxResponseBytes, err = intLimit("maxResponseBytes", 1024, 1048576); err != nil {
		return l, err
	}
	if l.MaxItemsPerPage, err = intLimit("maxItemsPerPage", 1, 100); err != nil {
		return l, err
	}
	ct, _ := lim.m["callTimeout"].(string)
	m := timeoutRe.FindStringSubmatch(ct)
	if m == nil {
		return l, refuse(RuleLimitOutOfRange, ptr(lim.path, "callTimeout"))
	}
	// Bound the number before scaling it: a large n would overflow
	// time.Duration and could wrap back into the allowed range.
	n, err := strconv.Atoi(m[1])
	if err != nil || (m[2] == "s" && n > 30) || (m[2] == "ms" && n > 30000) {
		return l, refuse(RuleLimitOutOfRange, ptr(lim.path, "callTimeout"))
	}
	if m[2] == "s" {
		l.CallTimeout = time.Duration(n) * time.Second
	} else {
		l.CallTimeout = time.Duration(n) * time.Millisecond
	}
	if l.CallTimeout < 100*time.Millisecond || l.CallTimeout > 30*time.Second {
		return l, refuse(RuleLimitOutOfRange, ptr(lim.path, "callTimeout"))
	}
	if lim.m["onOversize"] != "refuse" {
		return l, refuse(RuleOnOversizeNotRefuse, ptr(lim.path, "onOversize"))
	}
	return l, nil
}

func buildTools(spec obj) ([]*Tool, error) {
	raw, err := spec.child("tools")
	if err != nil {
		return nil, err
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, refuse(RuleInvalidType, "/spec/tools")
	}
	var tools []*Tool
	seen := map[string]bool{}
	for i, e := range list {
		path := ptr("/spec/tools", strconv.Itoa(i))
		to, err := asObj(e, path)
		if err != nil {
			return nil, err
		}
		if err := to.closed("id", "effect", "description", "inputSchema", "outputSchema", "source"); err != nil {
			return nil, err
		}
		t := &Tool{}
		if t.ID, err = to.str("id", toolIDRe); err != nil {
			return nil, err
		}
		if seen[t.ID] {
			return nil, refuse(RuleDuplicateToolID, ptr(path, "id"))
		}
		seen[t.ID] = true
		eff, err := to.str("effect", nil)
		if err != nil {
			return nil, err
		}
		if eff != "read" {
			return nil, refuse(RuleEffectNotRead, ptr(path, "effect"))
		}
		if t.Description, err = to.str("description", nil); err != nil {
			return nil, err
		}
		if _, ok := to.m["outputSchema"]; !ok {
			return nil, refuse(RuleOutputSchemaMissing, ptr(path, "outputSchema"))
		}
		if t.Input, t.InputRaw, err = compileSchema(to, "inputSchema"); err != nil {
			return nil, err
		}
		if t.Output, t.OutputRaw, err = compileSchema(to, "outputSchema"); err != nil {
			return nil, err
		}
		src, err := to.sub("source")
		if err != nil {
			return nil, err
		}
		if err := src.closed("kind", "collection", "op", "fields", "key", "arg"); err != nil {
			return nil, err
		}
		if k, err := src.str("kind", nil); err != nil {
			return nil, err
		} else if k != "static" {
			return nil, refuse(RuleNetworkTarget, ptr(src.path, "kind"))
		}
		op, err := src.str("op", nil)
		if err != nil {
			return nil, err
		}
		if op != "list" && op != "getByKey" {
			return nil, refuse(RuleSelectorUnknownOp, ptr(src.path, "op"))
		}
		t.Op = op
		if t.Collection, err = src.str("collection", identRe2()); err != nil {
			return nil, selectorErr(err)
		}
		if op == "getByKey" {
			if t.Key, err = src.str("key", identRe2()); err != nil {
				return nil, selectorErr(err)
			}
			if t.Arg, err = src.str("arg", identRe2()); err != nil {
				return nil, selectorErr(err)
			}
		} else {
			if _, ok := src.m["key"]; ok {
				return nil, refuse(RuleSelectorMissingField, ptr(src.path, "key"))
			}
			if _, ok := src.m["arg"]; ok {
				return nil, refuse(RuleSelectorMissingField, ptr(src.path, "arg"))
			}
		}
		fraw, err := src.child("fields")
		if err != nil {
			return nil, err
		}
		flist, ok := fraw.([]any)
		if !ok || len(flist) == 0 {
			return nil, refuse(RuleInvalidType, ptr(src.path, "fields"))
		}
		for j, f := range flist {
			s, ok := f.(string)
			if !ok {
				return nil, refuse(RuleInvalidType, ptr(ptr(src.path, "fields"), strconv.Itoa(j)))
			}
			if !identRe.MatchString(s) {
				return nil, refuse(RuleSelectorExpression, ptr(ptr(src.path, "fields"), strconv.Itoa(j)))
			}
			t.Fields = append(t.Fields, s)
		}
		tools = append(tools, t)
	}
	return tools, nil
}

func identRe2() *regexp.Regexp { return identRe }

// selectorErr turns a value-pattern refusal of a selector string into the
// selector_expression rule.
func selectorErr(err error) error {
	var le *LoadError
	if errors.As(err, &le) && le.Rule == RuleInvalidValue {
		return refuse(RuleSelectorExpression, le.Path)
	}
	return err
}

func compileSchema(to obj, key string) (*schema.Schema, json.RawMessage, error) {
	v := to.m[key]
	path := ptr(to.path, key)
	s, err := schema.Compile(v)
	if err != nil {
		var ce *schema.CompileError
		if errors.As(err, &ce) {
			return nil, nil, refuse(RuleSchemaOutsideSubset, path+ce.Path)
		}
		return nil, nil, refuse(RuleSchemaOutsideSubset, path)
	}
	b, err := canon.JCS(v)
	if err != nil {
		return nil, nil, refuse(RuleInvalidType, path)
	}
	return s, b, nil
}

func checkSelector(t *Tool, cols map[string][]map[string]any, path string) error {
	items, ok := cols[t.Collection]
	if !ok {
		return refuse(RuleSelectorMissingCollect, ptr(path, "collection"))
	}
	var itemSchema *schema.Schema
	switch t.Op {
	case "list":
		if t.Input.Type() != "object" {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
		if inputHasOtherThanCursor(t.Input) {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
		if !acceptsCursors(t.Input, "cursor") {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
		it := t.Output.Property2("items")
		if it == nil || it.Type() != "array" {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
		itemSchema = it.Items()
		if itemSchema.Type() != "object" {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
		if !acceptsCursors(t.Output, "nextCursor") {
			return refuse(RuleSelectorMissingField, ptr(path, "op"))
		}
	case "getByKey":
		itemSchema = t.Output
		argSchema := t.Input.Property2(t.Arg)
		if argSchema == nil || argSchema.Type() != "string" || !t.Input.RequiredProperty(t.Arg) {
			return refuse(RuleSelectorMissingField, ptr(path, "arg"))
		}
		if itemSchema.Property2(t.Key) == nil || !hasField(items, t.Key) {
			return refuse(RuleSelectorMissingField, ptr(path, "key"))
		}
		seen := map[string]bool{}
		for _, it := range items {
			k, ok := it[t.Key].(string)
			if !ok || seen[k] {
				return refuse(RuleSelectorMissingField, ptr(path, "key"))
			}
			seen[k] = true
		}
	}
	for i, f := range t.Fields {
		if itemSchema.Property2(f) == nil || !hasField(items, f) {
			return refuse(RuleSelectorMissingField, ptr(ptr(path, "fields"), strconv.Itoa(i)))
		}
	}
	return nil
}

// CursorMACLen is the length of the HMAC tag in a list cursor. A cursor is
// base64url (no padding) of a uvarint offset followed by the tag, so its
// length lies between the two bounds below.
const CursorMACLen = 16

var (
	minCursorLen = base64.RawURLEncoding.EncodedLen(1 + CursorMACLen)
	maxCursorLen = base64.RawURLEncoding.EncodedLen(binary.MaxVarintLen64 + CursorMACLen)
)

// acceptsCursors reports whether property name of obj accepts every cursor
// the resolver can emit and may be absent. On the input side the first call
// has no cursor; on the output side the final page has none. Otherwise a
// client receives a nextCursor it cannot send back, or a page fails output
// validation, and the rest of the collection is unreachable.
func acceptsCursors(obj *schema.Schema, name string) bool {
	c := obj.Property2(name)
	if c == nil || c.Type() != "string" || obj.RequiredProperty(name) {
		return false
	}
	minLen, maxLen, hasMax, restricted := c.StringConstraints()
	return !restricted && hasMax && maxLen >= maxCursorLen && minLen <= minCursorLen
}

func inputHasOtherThanCursor(s *schema.Schema) bool {
	for _, n := range s.PropertyNames() {
		if n != "cursor" {
			return true
		}
	}
	return false
}

func hasField(items []map[string]any, f string) bool {
	for _, it := range items {
		if _, ok := it[f]; ok {
			return true
		}
	}
	return false
}

// String is for diagnostics only and carries no data.
func (r *Revision) String() string { return fmt.Sprintf("revision(%s/%s)", r.Tenant, r.Endpoint) }
