package api_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"relayclock/internal/api"
	"relayclock/internal/domain"
	"relayclock/internal/journal"
	"relayclock/internal/report"
)

const trialURL = "/trials/dock-practice"

func fixture(t *testing.T, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "examples", file))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func request(t *testing.T, handler http.Handler, method, path string, body []byte, status int) []byte {
	t.Helper()
	res := httptest.NewRecorder()
	handler.ServeHTTP(res, httptest.NewRequest(method, path, bytes.NewReader(body)))
	if res.Code != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, res.Code, status, res.Body)
	}
	return res.Body.Bytes()
}

func readReview(t *testing.T, handler http.Handler) report.Review {
	t.Helper()
	var review report.Review
	raw := request(t, handler, http.MethodGet, trialURL+"/replay", nil, 200)
	if err := json.Unmarshal(raw, &review); err != nil {
		t.Fatal(err)
	}
	return review
}

func reopen(t *testing.T, dir string) http.Handler {
	t.Helper()
	store, err := journal.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return api.Handler(store)
}

func TestDockPractice(t *testing.T) {
	dir := t.TempDir()
	handler := reopen(t, dir)
	request(t, handler, http.MethodPost, "/trials", fixture(t, "dock.json"), 201)
	first := readReview(t, handler)
	if first.Replay.Revision != 1 || len(first.Splits) != 4 {
		t.Fatalf("unexpected import: %#v", first)
	}
	if bounds := first.Splits[0].Exchange.Time; bounds == nil || *bounds != (domain.Bounds{Lo: 38, Hi: 122}) {
		t.Fatalf("initial exchange got %v", bounds)
	}
	laneFive := first.Replay.Boundaries[2]
	if laneFive.Touch.Status != "ambiguous" || len(laneFive.Touch.Candidates) != 2 ||
		laneFive.Leave.Status != "missing" || first.Splits[3].Swim.Time != nil {
		t.Fatalf("unexpected lane five evidence: %#v", laneFive)
	}
	for _, o := range first.Replay.Observations {
		if o.Signal.ID == "l5-spare" && (o.Time != nil || o.Status != "uncalibrated") {
			t.Fatalf("uncalibrated camera projected: %#v", o)
		}
	}
	request(t, handler, http.MethodPut, trialURL+"/marks", fixture(t, "camera-shift.json"), 200)
	request(t, handler, http.MethodPut, trialURL+"/marks", fixture(t, "camera-shift.json"), 409)
	request(t, handler, http.MethodPost, trialURL+"/signals", fixture(t, "late-frame.json"), 200)
	handler = reopen(t, dir)
	result := readReview(t, handler)
	if bounds := result.Splits[3].Swim.Time; bounds == nil || *bounds != (domain.Bounds{Lo: 30598, Hi: 30682}) {
		t.Fatalf("late frame did not complete second swim: %#v", result.Splits[3])
	}
	csv := request(t, handler, http.MethodGet, trialURL+"/splits.csv", nil, 200)
	if want := fixture(t, "dock-r3.csv"); !bytes.Equal(csv, bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))) {
		t.Fatalf("CSV differs:\n%s", csv)
	}
}

func TestSharedOffsetTrial(t *testing.T) {
	handler := reopen(t, t.TempDir())
	request(t, handler, http.MethodPost, "/trials", fixture(t, "offset-practice.json"), 201)
	var review report.Review
	raw := request(t, handler, http.MethodGet, "/trials/offset-practice/replay", nil, 200)
	if err := json.Unmarshal(raw, &review); err != nil {
		t.Fatal(err)
	}
	for _, o := range review.Replay.Observations {
		if o.Signal.ID == "l4-touch1" {
			if o.Time == nil || *o.Time != (domain.Bounds{Lo: 29978, Hi: 30042}) ||
				o.Offset == nil || o.Offset.ID != "field-clock" {
				t.Fatalf("replay absolute range must include the shared offset: %#v", o)
			}
		}
	}
	if len(review.Splits) != 2 {
		t.Fatalf("unexpected splits: %#v", review.Splits)
	}
	if swim := review.Splits[0].Swim; swim.Basis != "absolute" ||
		swim.Time == nil || *swim.Time != (domain.Bounds{Lo: 28976, Hi: 29044}) {
		t.Fatalf("unshared start keeps absolute boundaries: %#v", swim)
	}
	if gap := review.Splits[0].Exchange; gap == nil || gap.Basis != "shared_offset" ||
		gap.Time == nil || *gap.Time != (domain.Bounds{Lo: 38, Hi: 122}) {
		t.Fatalf("shared offset must cancel in the exchange: %#v", gap)
	}
	if leg := review.Splits[1].Swim; leg.Basis != "shared_offset" ||
		leg.Time == nil || *leg.Time != (domain.Bounds{Lo: 30078, Hi: 30162}) {
		t.Fatalf("shared offset must cancel in the second leg: %#v", leg)
	}
	csv := request(t, handler, http.MethodGet, "/trials/offset-practice/splits.csv", nil, 200)
	if !bytes.Contains(csv, []byte("exchange,bounded,38,122,observed,l4-touch1,observed,l4-leave,shared_offset")) {
		t.Fatalf("CSV must record the measurement basis:\n%s", csv)
	}
	var stored domain.Trial
	raw = request(t, handler, http.MethodGet, "/trials/offset-practice", nil, 200)
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	if len(stored.Offsets) != 1 || stored.Sources[1].Offset != "field-clock" {
		t.Fatalf("stored trial must keep the offset declarations: %#v", stored.Sources)
	}
	broken := bytes.Replace(fixture(t, "offset-practice.json"), []byte(`"field-clock"`), []byte(`"other-clock"`), 1)
	request(t, handler, http.MethodPost, "/trials", broken, 400)
}

func TestInvalidBatchKeepsSnapshot(t *testing.T) {
	handler := reopen(t, t.TempDir())
	before := request(t, handler, http.MethodPost, "/trials", fixture(t, "dock.json"), 201)
	payload := []byte(`{"revision":1,"signals":[
	  {"id":"valid","source":"cam","lane":"L4","kind":"leave","raw":759},
	  {"id":"horn","source":"deck","kind":"start","raw":1010}
	]}`)
	request(t, handler, http.MethodPost, trialURL+"/signals", payload, 400)
	request(t, handler, http.MethodPut, trialURL+"/marks", []byte(`{"revision":1,"marks":null}`), 400)
	after := request(t, handler, http.MethodGet, trialURL, nil, 200)
	if !bytes.Equal(before, after) {
		t.Fatal("invalid input changed raw snapshot")
	}
	request(t, handler, http.MethodPut, trialURL+"/marks", []byte(`{"revision":1,"marks":[]}`), 200)
	result := readReview(t, handler)
	if result.Replay.Start.Signal != "horn" || result.Replay.Boundaries[0].Touch.Status != "missing" {
		t.Fatal("clearing calibration should leave the reference start and suppress uncalibrated touches")
	}
}
