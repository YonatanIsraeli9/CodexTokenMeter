package main

import (
    "os"
    "path/filepath"
    "testing"
)

func TestScanCountsAndQuotaFromRecordedEvents(t *testing.T) {
    root := t.TempDir()
    folder := filepath.Join(root, "2026", "12", "07")
    if err := os.MkdirAll(folder, 0700); err != nil { t.Fatal(err) }
    events := `{"timestamp":"2026-12-07T10:00:00Z","type":"turn_context","payload":{"model":"gpt-6.2-sol","effort":"medium","cwd":"C:\\Projects\\demo"}}
{"timestamp":"2026-12-07T10:00:01Z","type":"event_msg","payload":{"type":"user_message","message":"Check my app"}}
{"timestamp":"2026-12-07T10:00:02Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"Check my app"}]}}
{"timestamp":"2026-12-07T10:00:03Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":150,"cached_input_tokens":100,"output_tokens":20,"reasoning_output_tokens":10,"total_tokens":170}},"rate_limits":{"limit_id":"codex","primary":{"used_percent":18.5,"window_minutes":300,"resets_at":1796643000}}}}
{"timestamp":"2026-12-07T10:00:04Z","type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":190,"cached_input_tokens":120,"output_tokens":30,"reasoning_output_tokens":15,"total_tokens":220}}}}
`
    if err:=os.WriteFile(filepath.Join(folder,"sample.jsonl"), []byte(events),0600);err!=nil {t.Fatal(err)}
    rows,n,warn,quota:=scan(root)
    if n!=1 || warn!=0 {t.Fatalf("files=%d warnings=%d",n,warn)}
    if len(rows)!=1 {t.Fatalf("want one task, got %d: %+v",len(rows),rows)}
    r:=rows[0]
    if r.U.Total!=220 || r.U.Input!=190 || r.U.Cached!=120 || r.U.Output!=30 || r.U.Reason!=15 {
        t.Fatalf("unexpected usage: %+v",r.U)
    }
    if r.Effort!="medium" || r.Model!="gpt-6.2-sol" || r.Prompt!="Check my app" {t.Fatalf("unexpected task: %+v",r)}
    q,ok:=quota["codex/300"]
    if !ok || q.Window.Used==nil || *q.Window.Used!=18.5 {t.Fatalf("invalid quota: %#v",quota)}
}

func TestCleanMasksLocalPaths(t *testing.T) {
    got:=clean("open C:\\Users\\Me\\secret.txt")
    if got=="open C:\\Users\\Me\\secret.txt" {t.Fatalf("path not masked: %s",got)}
}
