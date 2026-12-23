package contract

import "testing"

func TestUnreadMemoryNoticeShape(t *testing.T) {
	schema, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	doc := func(notice string) []byte {
		return []byte(`{"schemaVersion":2,"items":[],"omitted":0,"unread":[` + notice + `]}`)
	}
	good := []string{
		`{"code":"unsupported_schema","project":"example-invoices","files":3,"refusedFiles":1,"file":"later.md","recordsLeftOut":true,"text":"Example reason."}`,
		`{"code":"memory_scan_incomplete","project":"example-invoices","recordsLeftOut":true,"text":"Example reason."}`,
		`{"code":"byte_limit","project":"example-invoices","files":2,"recordsLeftOut":false,"text":"Example reason."}`,
	}
	for _, notice := range good {
		if err := schema.Validate("memoryDecisions", doc(notice)); err != nil {
			t.Errorf("%s: %v", notice, err)
		}
	}
	bad := []string{
		`{"project":"example-invoices","recordsLeftOut":true,"text":"Example reason."}`,
		`{"code":"byte_limit","project":"example-invoices","text":"Example reason."}`,
		`{"code":"byte_limit","project":"example-invoices","recordsLeftOut":"yes","text":"Example reason."}`,
		`{"code":"byte_limit","project":"example-invoices","files":0,"recordsLeftOut":false,"text":"Example reason."}`,
		`{"code":"byte_limit","project":"example-invoices","recordsLeftOut":false}`,
	}
	for _, notice := range bad {
		if schema.Validate("memoryDecisions", doc(notice)) == nil {
			t.Errorf("accepted %s", notice)
		}
	}
}
