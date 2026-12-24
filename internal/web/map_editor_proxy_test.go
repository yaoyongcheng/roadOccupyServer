package web

import (
	"strings"
	"testing"
)

func TestRewriteMapEditorHTML(t *testing.T) {
	input := `<!doctype html>
<html><head>
<link rel="icon" href="/zjwf.ico" />
<link href="//db.onlinewebfonts.com/c/abc?family=HarmonyOS" rel="stylesheet" />
<link href="https://example.com/a.css" rel="stylesheet" />
<script type="module" crossorigin src="/assets/index-DezgBkk2.js"></script>
<link rel="stylesheet" crossorigin href="/assets/index-CHZHy8jP.css">
</head></html>`
	output := rewriteMapEditorHTML(input)

	for _, want := range []string{
		`href="/map-editor/zjwf.ico"`,
		`src="/map-editor/assets/index-DezgBkk2.js"`,
		`href="/map-editor/assets/index-CHZHy8jP.css"`,
		`href="//db.onlinewebfonts.com/c/abc?family=HarmonyOS"`,
		`href="https://example.com/a.css"`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("HTML 重写缺少 %s\n%s", want, output)
		}
	}
}

func TestRewriteMapEditorJS(t *testing.T) {
	input := `const __vite__mapDeps=(i,m=__vite__mapDeps,d=(m.f||(m.f=["assets/Overview-ex3YTO-Y.js","assets/Overview-CYWRjgsH.css"])))=>i.map(i=>d[i]);` +
		`const logo="/assets/logo-Q4gNiKu7.svg";if(r.startsWith("/assets/"))return r;` +
		`Hge="modulepreload",Fge=function(e){return"/"+e},s5={};` +
		`const wx=Mme({history:rme("/"),routes:Ax,scrollBehavior:()=>({left:0,top:0})});` +
		`const other="/src/assets/account/delete.svg";`
	output := rewriteMapEditorJS(input)

	for _, want := range []string{
		`logo="/map-editor/assets/logo-Q4gNiKu7.svg"`,
		`r.startsWith("/map-editor/assets/")`,
		`Fge=function(e){return"/map-editor/"+e}`,
		`history:rme("/map-editor/")`,
		`"assets/Overview-ex3YTO-Y.js"`,
		`other="/src/assets/account/delete.svg"`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("JS 重写缺少 %s\n%s", want, output)
		}
	}
	if strings.Contains(output, `"/assets/logo`) {
		t.Fatalf("仍存在未改写的根绝对资源路径：%s", output)
	}
}

func TestRewriteMapEditorCSS(t *testing.T) {
	input := `@font-face{src:url(/assets/font.woff2)}.a{background:url("/assets/bg.svg")}.b{background:url('/assets/x.png')}.c{background:url(data:image/png;base64,AAAA)}`
	output := rewriteMapEditorCSS(input)
	for _, want := range []string{
		`url(/map-editor/assets/font.woff2)`,
		`url("/map-editor/assets/bg.svg")`,
		`url('/map-editor/assets/x.png')`,
		`url(data:image/png;base64,AAAA)`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("CSS 重写缺少 %s\n%s", want, output)
		}
	}
}

func TestEditorContentKind(t *testing.T) {
	cases := []struct {
		rel         string
		contentType string
		want        string
	}{
		{"/", "text/html", "html"},
		{"/map-locator", "text/html; charset=utf-8", "html"},
		{"/map-locator", "", "html"},
		{"/assets/index.js", "application/javascript", "js"},
		{"/assets/chunk.js", "", "js"},
		{"/assets/index.css", "text/css", "css"},
		{"/assets/logo.svg", "image/svg+xml", "other"},
		{"/zjwf.ico", "image/x-icon", "other"},
	}
	for _, tc := range cases {
		if got := editorContentKind(tc.rel, tc.contentType); got != tc.want {
			t.Fatalf("editorContentKind(%q, %q) = %q，期望 %q", tc.rel, tc.contentType, got, tc.want)
		}
	}
}
