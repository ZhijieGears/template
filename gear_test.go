package template

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gearkit "github.com/ZhijieGears/gearkit/go"
	"github.com/ZhijieGears/gearkit/go/datapack"
	"go.yaml.in/yaml/v4"

	"github.com/ZhijieGears/template/internal/casejson"
	"github.com/ZhijieGears/template/internal/describe"
)

func dataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := datapack.Install(dir, Manifest); err != nil {
		t.Fatal(err)
	}
	return dir
}

func serverWith(t *testing.T, dir string, c gearkit.Config) *httptest.Server {
	t.Helper()
	h, err := Open(dir, c)
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(gearkit.Mux(gearkit.Gear{Name: "template", Version: "test", Manifest: Manifest, Handler: h},
		false, slog.New(slog.NewJSONHandler(io.Discard, nil))))
	t.Cleanup(s.Close)
	return s
}

func paths(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	path := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "  /") && strings.HasSuffix(line, ":") {
			path = strings.TrimSuffix(strings.TrimSpace(line), ":")
		} else if id, ok := strings.CutPrefix(strings.TrimSpace(line), "operationId: "); ok {
			out[id] = path
		}
	}
	return out
}

var batch = map[string]struct {
	field string
	item  []string
}{
	"fillDocx":   {"data", []string{"data"}},
	"fillXlsx":   {"data", []string{"data"}},
	"fillPptx":   {"data", []string{"data"}},
	"renderText": {"", nil},
}

func described(t *testing.T, r map[string]any) {
	t.Helper()
	f, ok := r["file"].(string)
	if !ok {
		return
	}
	b, err := base64.StdEncoding.DecodeString(f)
	if err != nil {
		t.Fatal(err)
	}
	d, err := describe.File(b)
	if err != nil {
		t.Fatalf("filled file: %v", err)
	}
	j, _ := json.Marshal(d)
	var v map[string]any
	if err := casejson.Decode(j, &v); err != nil {
		t.Fatal(err)
	}
	r["file"] = v
}

func item(c map[string]any, keys []string) any {
	if len(keys) == 1 && !strings.Contains(keys[0], ":") {
		return c[keys[0]]
	}
	m := map[string]any{}
	for _, k := range keys {
		from, to, ok := strings.Cut(k, ":")
		if !ok {
			to = from
		}
		m[to] = c[from]
	}
	return m
}

func results(c map[string]any, keys []string) map[string]any {
	r := map[string]any{}
	for k, v := range c {
		if k != "params" && k != "note" && !slices.ContainsFunc(keys, func(key string) bool { return strings.Split(key, ":")[0] == k }) {
			r[k] = v
		}
	}
	return r
}

func TestItemTakesTheBatchFields(t *testing.T) {
	c := map[string]any{"a": 1.0, "a_text": "x", "b": true, "params": map[string]any{}}
	for _, k := range []struct {
		keys []string
		want any
	}{
		{[]string{"a"}, 1.0},
		{[]string{"a_text:a"}, map[string]any{"a": "x"}},
		{[]string{"a_text:a", "b"}, map[string]any{"a": "x", "b": true}},
	} {
		if got := item(c, k.keys); !reflect.DeepEqual(got, k.want) {
			t.Errorf("item(%v) = %v, want %v", k.keys, got, k.want)
		}
	}
}

func TestCaseFilesKeepNumberText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "op.json")
	if err := os.WriteFile(path, []byte(`{"operation": "op", "cases": [{"a": 1.10, "b": "1.10"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f := readCases(t, path)
	if want := []map[string]any{{"a": json.Number("1.10"), "b": "1.10"}}; f.Operation != "op" || !reflect.DeepEqual(f.Cases, want) {
		t.Errorf("got %#v", f)
	}
}

type caseFile struct {
	Operation string           `json:"operation"`
	Cases     []map[string]any `json:"cases"`
}

func readCases(t *testing.T, path string) caseFile {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f caseFile
	if err := casejson.Decode(raw, &f); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return f
}

func post(t *testing.T, url string, body any) (int, string, []byte) {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), out
}

func TestManifestListsEveryOperation(t *testing.T) {
	if !strings.Contains(string(Manifest), "name: template\n") {
		t.Fatalf("manifest: %s", Manifest)
	}
	for op := range paths(t) {
		if !strings.Contains(string(Manifest), "  "+op+":") {
			t.Errorf("gear.yaml does not list %s", op)
		}
	}
}

func TestServes(t *testing.T) {
	dir := dataDir(t)
	if len(paths(t)) == 0 {
		if _, err := Open(dir, gearkit.Config{}); err == nil {
			t.Fatal("the Gear starts without any operation in its contract")
		}
		return
	}
	s := serverWith(t, dir, gearkit.Config{})
	resp, err := http.Get(s.URL + "/manifest")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, _ := io.ReadAll(resp.Body); !bytes.Equal(b, Manifest) {
		t.Errorf("manifest: %s", b)
	}
	code, _, body := post(t, s.URL+"/nope", map[string]any{})
	if code != http.StatusNotFound || !strings.Contains(string(body), gearkit.CodeNotFound) {
		t.Errorf("unknown path: %d %s", code, body)
	}
}

func TestCasesOverHTTP(t *testing.T) {
	paths := paths(t)
	files, _ := filepath.Glob(filepath.Join("tests", "cases", "*.json"))
	if len(files) != len(paths) {
		t.Fatalf("%d case files for %d operations", len(files), len(paths))
	}
	if len(files) == 0 {
		return
	}
	dir := dataDir(t)
	for mode, c := range gearkit.LoadModes() {
		t.Run(mode, func(t *testing.T) { casesOverHTTP(t, serverWith(t, dir, c), paths, files) })
	}
}

func casesOverHTTP(t *testing.T, s *httptest.Server, paths map[string]string, files []string) {
	for _, path := range files {
		f := readCases(t, path)
		in, ok := batch[f.Operation]
		if !ok {
			t.Fatalf("%s: no batch field for %s", path, f.Operation)
		}
		if in.field == "" {
			for _, c := range f.Cases {
				code, _, body := post(t, s.URL+paths[f.Operation], c["request"])
				var got map[string]any
				if code != http.StatusOK || casejson.Decode(body, &got) != nil {
					t.Fatalf("%s: status %d %s", f.Operation, code, body)
				}
				want := maps.Clone(c)
				delete(want, "request")
				delete(want, "note")
				if !casejson.Same(got, want) {
					t.Errorf("%s %v:\n got  %v\n want %v", f.Operation, c["note"], got, want)
				}
			}
			continue
		}
		batches := map[string][]map[string]any{}
		var order []string
		for _, c := range f.Cases {
			key, _ := json.Marshal(c["params"])
			if _, ok := batches[string(key)]; !ok {
				order = append(order, string(key))
			}
			batches[string(key)] = append(batches[string(key)], c)
		}
		limit := maxItems(t, paths[f.Operation], in.field)
		for _, key := range order {
			for cases := range slices.Chunk(batches[key], limit) {
				postBatch(t, s, paths[f.Operation], f.Operation, key, in.field, in.item, cases)
			}
		}
	}
}

func postBatch(t *testing.T, s *httptest.Server, path, op, key, field string, keys []string, cases []map[string]any) {
	t.Helper()
	req := map[string]any{}
	if p, ok := cases[0]["params"].(map[string]any); ok {
		maps.Copy(req, p)
	}
	items := []any{}
	for _, c := range cases {
		items = append(items, item(c, keys))
	}
	req[field] = items
	code, _, body := post(t, s.URL+path, req)
	if code != http.StatusOK {
		t.Fatalf("%s: status %d %s", op, code, body)
	}
	var got struct{ Results []map[string]any }
	if err := casejson.Decode(body, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Results) != len(cases) {
		t.Fatalf("%s %s: %d results for %d cases", op, key, len(got.Results), len(cases))
	}
	for i, c := range cases {
		described(t, got.Results[i])
		if want := results(c, keys); !casejson.Same(got.Results[i], want) {
			t.Errorf("%s %v %v %v:\n got  %v\n want %v", op, c["note"], item(c, keys), c["params"], got.Results[i], want)
		}
	}
}

func maxItems(t *testing.T, path, field string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("contract", "openapi.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := yaml.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	at := func(v any, keys ...string) any {
		for _, k := range keys {
			m, _ := v.(map[string]any)
			v = m[k]
			if r, _ := v.(map[string]any); r != nil {
				if ref, ok := r["$ref"].(string); ok {
					v = doc
					for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
						m, _ := v.(map[string]any)
						v = m[part]
					}
				}
			}
		}
		return v
	}
	n, ok := at(doc, "paths", path, "post", "requestBody", "content", "application/json", "schema", "properties", field, "maxItems").(int)
	if !ok {
		return math.MaxInt
	}
	return n
}

var rejected = []struct {
	name, path string
	body       any
}{
	{"no data", "/docx/fill", map[string]any{"template": "UEs="}},
	{"empty data", "/xlsx/fill", map[string]any{"template": "UEs=", "data": []any{}}},
	{"no template", "/pptx/fill", map[string]any{"data": []any{map[string]any{}}}},
	{"a data set that is not an object", "/docx/fill", map[string]any{"template": "UEs=", "data": []any{1}}},
	{"too many data sets", "/text/render", map[string]any{"template": "x", "data": make([]map[string]any, 1001)}},
	{"unknown escape", "/text/render", map[string]any{"template": "x", "data": []any{map[string]any{}}, "escape": "js"}},
	{"a partial that is not text", "/text/render", map[string]any{"template": "x", "data": []any{map[string]any{}}, "partials": map[string]any{"p": 1}}},
}

func TestLimitsFromConfig(t *testing.T) {
	for _, c := range []struct {
		name, config string
		body         map[string]any
		code         string
	}{
		{"template_bytes", `{"limits": {"template_bytes": 10}}`, map[string]any{"template": "0123456789", "partials": map[string]any{"p": "x"}}, "too_large"},
		{"output_bytes", `{"limits": {"output_bytes": 100}}`, map[string]any{"template": "{{#a}}0123456789{{/a}}"}, "output_bytes"},
		{"time_ms", `{"limits": {"time_ms": 1, "iterations": 1000000000}}`, map[string]any{"template": "{{#a}}{{#a}}{{#a}}{{#a}}.{{/a}}{{/a}}{{/a}}{{/a}}"}, "time"},
	} {
		s := serverWith(t, dataDir(t), gearkit.Config{Raw: []byte(c.config)})
		c.body["data"] = []any{map[string]any{"a": make([]int, 200)}}
		code, _, body := post(t, s.URL+"/text/render", c.body)
		var got struct {
			Results []struct {
				Problems []struct{ Code string }
			}
		}
		if code != http.StatusOK || json.Unmarshal(body, &got) != nil || len(got.Results) != 1 || len(got.Results[0].Problems) != 1 || got.Results[0].Problems[0].Code != c.code {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
	}
	for _, config := range []string{`{"limits": {"depth": 0}}`, `{"limits": {"time_ms": 600001}}`, `{"limits": {"ratio": 1101}}`, `{"limits": {"nope": 1}}`} {
		if _, err := Open(dataDir(t), gearkit.Config{Raw: []byte(config)}); err == nil {
			t.Errorf("%s: accepted", config)
		}
	}
}

func TestRequestTimeBudget(t *testing.T) {
	s := serverWith(t, dataDir(t), gearkit.Config{Raw: []byte(`{"limits": {"iterations": 1000000000, "time_ms": 600000}}`)})
	b, _ := json.Marshal(map[string]any{"template": "{{#a}}{{#a}}{{#a}}{{#a}}.{{/a}}{{/a}}{{/a}}{{/a}}", "data": []any{map[string]any{"a": make([]int, 200)}}})
	req, _ := http.NewRequest(http.MethodPost, s.URL+"/text/render", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Gear-Timeout", "50")
	start := time.Now()
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	out, _ := io.ReadAll(resp.Body)
	var p map[string]any
	_ = json.Unmarshal(out, &p)
	if resp.StatusCode != http.StatusGatewayTimeout || p["code"] != gearkit.CodeTimeout || p["retryable"] != true || time.Since(start) > 5*time.Second {
		t.Errorf("%d %s after %v", resp.StatusCode, out, time.Since(start))
	}
}

func TestRejectedRequests(t *testing.T) {
	server := sync.OnceValue(func() *httptest.Server { return serverWith(t, dataDir(t), gearkit.Config{}) })
	for _, c := range rejected {
		code, ct, body := post(t, server().URL+c.path, c.body)
		var p map[string]any
		_ = json.Unmarshal(body, &p)
		if code != http.StatusBadRequest || ct != "application/problem+json" || p["code"] != gearkit.CodeInvalidRequest || p["retryable"] != false {
			t.Errorf("%s: %d %s %s", c.name, code, ct, body)
		}
	}
}
