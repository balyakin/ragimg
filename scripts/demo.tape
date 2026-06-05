Output docs/demo.gif

Set FontSize 16
Set Width 1100
Set Height 720

Type "ragimg index --docs testdata/demo-docs --output chunks.jsonl --dry-run"
Enter
Sleep 2s

Type "ragimg preview --image testdata/demo-docs/images/architecture.svg --context \"OAuth2 flow diagram\" --alt \"OAuth2 architecture\" --dry-run"
Enter
Sleep 2s

Type "ragimg report --input testdata/demo-chunks.jsonl --output /tmp/ragimg-report.html --docs-root testdata/demo-docs"
Enter
Sleep 1s
