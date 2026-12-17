// Command mfr opens the MFR feed reader window.
package main

import (
	"github.com/webview/webview_go"
)

func main() {
	w := webview.New(false)
	defer w.Destroy()

	w.SetTitle("MFR — Minimalistic Feed Reader")
	w.SetSize(1024, 768, webview.HintNone)
	w.SetHtml(`<!doctype html>
<html>
  <head><meta charset="utf-8"><title>MFR</title></head>
  <body><h1>MFR</h1><p>Skeleton — UI comes in milestone 4.</p></body>
</html>`)
	w.Run()
}
