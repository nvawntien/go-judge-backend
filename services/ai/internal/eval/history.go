package eval

import (
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"os"
	"slices"
	"strings"
)

func History(w io.Writer, paths []string) error {
	var reports []Report
	keys := make(map[string]bool)
	for _, path := range paths {
		report, err := readReport(path)
		if err != nil {
			return fmt.Errorf("read report %q: %w", path, err)
		}
		for key := range report.Metrics {
			keys[key] = true
		}
		reports = append(reports, report)
	}
	slices.SortStableFunc(reports, func(a, b Report) int { return b.Time.Compare(a.Time) })
	names := make([]string, 0, len(keys))
	for key := range keys {
		names = append(names, key)
	}
	slices.Sort(names)
	return historyPage.Execute(w, struct {
		Reports []Report
		Metrics []string
	}{reports, names})
}

func readReport(path string) (Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer f.Close()
	var report Report
	const maxReportSize = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(f, maxReportSize+1))
	if err != nil {
		return Report{}, err
	}
	if len(raw) > maxReportSize || json.Unmarshal(raw, &report) != nil ||
		report.Schema != 1 || report.Dataset == "" || report.Time.IsZero() || (report.Mode != "live" && report.Mode != "offline") {
		return Report{}, fmt.Errorf("invalid evaluation report")
	}
	return report, nil
}

var historyPage = template.Must(template.New("history").Funcs(template.FuncMap{
	"label": func(s string) string { return strings.ReplaceAll(s, "_", " ") },
	"metric": func(metrics map[string]Metric, key string) string {
		m, ok := metrics[key]
		if !ok {
			return "—"
		}
		if strings.HasSuffix(key, "_ms") {
			return fmt.Sprintf("%.1f ms (%d)", m.Value, m.Samples)
		}
		return fmt.Sprintf("%.1f%% (%d)", m.Value*100, m.Samples)
	},
	"ratio": func(key string) bool { return !strings.HasSuffix(key, "_ms") },
}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Assistant evaluation history</title>
<style>
body { margin: clamp(1rem, 3vw, 3rem); font: 15px/1.5 system-ui, sans-serif; color: #152b3e; background: #f5f7fb; }
h1 { font-size: 1.55rem; margin: 0; }
p { color: #46576a; }
meter { display: block; width: 100%; height: .75rem; accent-color: #137666; }
.pass { color: #146652; }
.fail { color: #ae3415; }
td:first-child, th:first-child { position: sticky; left: 0; background: #eef3fa; }
td { font-variant-numeric: tabular-nums; }
section { overflow-x: auto; }
table { border-collapse: collapse; background: white; }
td, th { padding: .75rem; text-align: left; border-bottom: 1px solid #d4dee8; white-space: nowrap; }
th { background: #dde9f4; }
</style>
</head>
<body>
<h1>Assistant evaluation history</h1>
<p>Newest runs first. Compare the same dataset, mode and suite. Parentheses show sample counts. A dash means no measurement. A plus sign marks incomplete billing.</p>
<section aria-label="Evaluation runs">
<table>
<thead><tr><th scope="col">UTC run</th><th scope="col">Dataset</th><th scope="col">Mode / suite</th><th scope="col">Model</th><th scope="col">Result</th><th scope="col">Cases</th><th scope="col">Known USD</th><th scope="col">Calls</th>{{range .Metrics}}<th scope="col">{{label .}}</th>{{end}}</tr></thead>
<tbody>
{{range $row := .Reports}}<tr><td>{{.Time.Format "2006-01-02 15:04:05"}}</td><td>{{.Dataset}}{{with .Split}} / {{.}}{{end}}</td><td>{{.Mode}} / {{.Suite}}</td><td>{{if .ChatModel}}{{.ChatModel}}{{else}}—{{end}}</td><td>{{if .Passed}}<strong class="pass">Pass</strong>{{else}}<strong class="fail">Fail</strong>{{end}}{{with .Failure}} ({{label .}}){{end}}</td><td>{{len .Cases}}</td><td>{{printf "%.6f" .KnownSpendUSD}}{{if .SpendIncomplete}}+{{end}}</td><td>{{.ProviderCalls}}</td>{{range $.Metrics}}<td>{{metric $row.Metrics .}}{{if ratio .}}{{with index $row.Metrics .}}{{if .Samples}}<meter min="0" max="1" value="{{.Value}}" aria-label="Score"></meter>{{end}}{{end}}{{end}}</td>{{end}}</tr>{{end}}
</tbody>
</table>
</section>
</body>
</html>`))
