package commands

import (
	"errors"
	"html/template"
	"os"
	"path/filepath"
)

func writePreviewBatchHTML(directory string, report previewBatchReport) error {
	relative := func(path string) string {
		if path == "" {
			return ""
		}
		rel, err := filepath.Rel(directory, path)
		if err != nil || !filepath.IsLocal(rel) {
			return ""
		}
		return filepath.ToSlash(rel)
	}
	labels := map[string]string{
		"passed": "通过", "captured": "已截图", "different": "超出阈值",
		"failed": "失败", "cancelled": "已取消", "not_run": "未运行",
		"match": "一致", "size_mismatch": "尺寸不同",
	}
	status := func(value string) string {
		if label := labels[value]; label != "" {
			return label
		}
		return value
	}
	page, err := template.New("preview").Funcs(template.FuncMap{"asset": relative, "status": status}).Parse(previewBatchHTML)
	if err != nil {
		return err
	}
	output, err := os.OpenFile(report.HTMLPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	return errors.Join(page.Execute(output, report), output.Close())
}

const previewBatchHTML = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Unity 预览报告</title>
<style>
:root{color-scheme:light dark;font-family:system-ui,sans-serif;line-height:1.6}
body{max-width:72rem;margin:2rem auto;padding:0 1rem}
header,article{padding-block:1rem;border-bottom:1px solid GrayText}
h1,h2,p,figure{margin:.25rem 0 .5rem}
.case-status{font-size:1rem;font-weight:500;padding-inline:.5rem}
.failed,.different{color:#c43929}
.images{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,15rem),1fr));gap:1rem}
img{display:block;max-width:100%;height:auto;border:1px solid GrayText;border-radius:.3rem}
figcaption{margin-top:.3rem}
</style>
</head>
<body>
<header><h1>Unity 预览报告</h1><a href="report.json">JSON 结果</a><span class="case-status">退出码 {{.ExitCode}}</span></header>
<main>
{{with .Session}}
<p>复用 Player {{.PlayerPID}} · 已发送 {{.Requests}} 项{{with .PlayerExitCode}} · 进程退出码 {{.}}{{end}}</p>
{{if .Error}}<p class="failed">{{.Error}}</p>{{end}}
{{end}}
{{range .Cases}}
<article>
<h2>{{.ID}} <span class="case-status {{.Status}}">{{status .Status}}</span></h2>
{{if .Width}}<p>{{.Width}} × {{.Height}}</p>{{end}}
{{if .Message}}<p>{{.Message}}</p>{{end}}
{{with .Preview}}
  {{with .Crop}}<p>裁切 {{.Width}} × {{.Height}}，左上角（{{.X}}, {{.Y}}）</p>{{end}}
  {{with .Sample}}<p>动画 {{.Clip}} · 采样 {{.Time}} 秒 / 总长 {{.Length}} 秒</p>{{end}}
  {{with asset .LogFile}}<p><a href="{{.}}">Player 日志</a></p>{{end}}
{{end}}
<div class="images">
{{range .Comparisons}}
  {{$label := "预览基线"}}
  {{if eq .Image "before"}}{{$label = "替换前基线"}}{{end}}
  {{if eq .Image "node"}}{{continue}}{{end}}
  {{with asset .BaselineImagePath}}<figure><a href="{{.}}"><img src="{{.}}" alt="{{$label}}" loading="lazy"></a><figcaption>{{$label}}</figcaption></figure>{{end}}
{{end}}
{{with .Preview}}
  {{$after := "预览结果"}}
  {{if .BeforeImagePath}}{{$after = "替换后"}}{{end}}
  {{with asset .BeforeImagePath}}<figure><a href="{{.}}"><img src="{{.}}" alt="替换前" loading="lazy"></a><figcaption>替换前</figcaption></figure>{{end}}
  {{with asset .ImagePath}}
  <figure><a href="{{.}}"><img src="{{.}}" alt="{{$after}}" loading="lazy"></a><figcaption>{{$after}}</figcaption></figure>
  {{end}}
{{end}}
{{range .Comparisons}}{{if eq .Image "preview"}}
  {{with asset .DiffPath}}<figure><a href="{{.}}"><img src="{{.}}" alt="预览差异" loading="lazy"></a><figcaption>预览差异</figcaption></figure>{{end}}
{{end}}{{end}}
{{with .Change}}
  {{with asset .DiffPath}}<figure><a href="{{.}}"><img src="{{.}}" alt="替换前后差异" loading="lazy"></a><figcaption>替换前后差异</figcaption></figure>{{end}}
{{end}}
</div>
{{if and .Preview .Preview.NodeCapture}}
<div class="images">
{{range .Comparisons}}{{if eq .Image "node"}}
  {{with asset .BaselineImagePath}}<figure><a href="{{.}}"><img src="{{.}}" alt="节点基线" loading="lazy"></a><figcaption>节点基线</figcaption></figure>{{end}}
{{end}}{{end}}
{{with .Preview.NodeCapture}}
  <figure><a href="{{asset .ImagePath}}"><img src="{{asset .ImagePath}}" alt="节点截图" loading="lazy"></a><figcaption>{{.Path}} · {{.Bounds.Width}} × {{.Bounds.Height}}，左上角（{{.Bounds.X}}, {{.Bounds.Y}}）</figcaption></figure>
{{end}}
{{range .Comparisons}}{{if eq .Image "node"}}
  {{with asset .DiffPath}}<figure><a href="{{.}}"><img src="{{.}}" alt="节点差异" loading="lazy"></a><figcaption>节点差异</figcaption></figure>{{end}}
{{end}}{{end}}
</div>
{{end}}
{{with .Change}}<p>{{.ChangedPixels}} / {{.TotalPixels}} 个像素发生变化</p>{{end}}
{{if .Comparisons}}
<ul>
{{range .Comparisons}}
<li>{{if eq .Image "before"}}替换前{{else if eq .Image "node"}}节点{{else}}预览结果{{end}}与基线对比 · {{status .Status}}
{{if .TotalPixels}}（{{.ChangedPixels}} / {{.TotalPixels}} 个像素）{{end}}
{{with asset .DiffPath}}<a href="{{.}}">差异图</a>{{end}}
{{if .Message}} · {{.Message}}{{end}}</li>
{{end}}
</ul>
{{end}}
</article>
{{end}}
</main>
</body>
</html>`
