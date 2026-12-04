package app

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bpineau/legidor/internal/cache"
	"github.com/bpineau/legidor/internal/model"
)

func TestConsultationKeepsScopeAndUncertainty(t *testing.T) {
	root := t.TempDir()
	t.Setenv("LEGIDOR_CACHE_DIR", root)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	disk := cache.New(filepath.Join(root, "production"))
	const id = "LEGIARTI000000000001"
	seedResponse(t, disk, "/consult/getArticle", map[string]string{"id": id},
		`{"article":{"id":"LEGIARTI000000000001","num":"1","texteHtml":"<p>I.- Alpha.</p><p>II.- Beta.</p><img src='figure'>","textTitles":[{"id":"LEGITEXT000000000001","titreLong":"Code civil"}]}}`)
	input := `{"ref":"LEGIARTI000000000001","date":"2024-01-01","part":"III"}`
	var out, diag bytes.Buffer
	run := func(args ...string) int {
		out.Reset()
		return Run(context.Background(), append(args, "--offline", "--json"), strings.NewReader(input), &out, &diag)
	}
	if exit := run("check", "-"); exit != 3 {
		t.Fatalf("check = %d: %s", exit, &out)
	}
	var check model.Check
	if err := json.Unmarshal(out.Bytes(), &check); err != nil || check.Identity != "confirmed" || check.Version != "not_evaluated" {
		t.Errorf("unknown version reported as established: %s", &out)
	}
	if exit := run("resolve", id, "--part", "I"); exit != 0 {
		t.Errorf("intact subdivision: %d %s", exit, &out)
	}
	if exit := run("resolve", id, "--part", "III"); exit == 0 || !strings.Contains(out.String(), "PART_NOT_FOUND") {
		t.Errorf("absent subdivision: %d %s", exit, &out)
	}
	// Both requested versions include intact text in I and an omitted image in II.
	seedResponse(t, disk, "/consult/getArticle", map[string]string{"id": id},
		`{"article":{"id":"LEGIARTI000000000001","num":"1","dateDebut":"2024-01-01","texteHtml":"<p>I.- Alpha.</p><p>II.- Beta.</p><img src='figure'>","textTitles":[{"id":"LEGITEXT000000000001","titreLong":"Code civil"}]}}`)
	if exit := run("diff", id, "--from", "2024-02-01", "--to", "2024-03-01", "--part", "I"); exit != 0 {
		t.Errorf("intact subdivision diff: %d %s", exit, &out)
	}
	if exit := run("diff", id, "--from", "2024-02-01", "--to", "2024-03-01", "--part", "II"); exit != 3 {
		t.Errorf("incomplete subdivision diff: %d %s", exit, &out)
	}

}

func TestDiffKeepsSectionOrderAndInterveningText(t *testing.T) {
	a := model.Document{Text: "AxyBz", Parts: []model.Part{{Label: "A", Start: 0, End: 1, Parent: -1}, {Label: "B", Start: 3, End: 4, Parent: -1}}}
	b := a
	b.Text = "AuxBz"
	if len(diffChanges(a, b)) == 0 {
		t.Error("change between parts disappeared")
	}
	b.Text = "AxyBt"
	if len(diffChanges(a, b)) == 0 {
		t.Error("change after last part disappeared")
	}
	a = documentForDiff("I.- First.\nII.- Second.\nIII.- Third.")
	b = documentForDiff("II.- Second.\nI.- First.\nIII.- Third.")
	if len(diffChanges(a, b)) == 0 {
		t.Error("reordered parts reported as identical")
	}
}
