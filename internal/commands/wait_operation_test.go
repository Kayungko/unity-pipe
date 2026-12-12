package commands

import "testing"

func TestOperationReceipts(t *testing.T) {
	for data, want := range map[string]string{
		`{"status":"queued","buildId":"a"}`:                            "build",
		`{"command":"recompile","result":{"runId":"a"}}`:               "compile",
		`{"command":"run_tests","result":{"runId":"a"}}`:               "test",
		`{"command":"run_tests","result":{"runId":"a","buildId":"b"}}`: "",
		`{"command":"exec","result":{"runId":"a"}}`:                    "",
		`{"command":"recompile","result":{}}`:                          "",
		`{"command":"run_tests","buildId":"a"}`:                        "",
		`{"status":"completed","buildId":"a"}`:                         "",
		`{"buildId":" "}`:                                              "",
	} {
		op, id, err := parseOperation([]byte(`{"ok":true,"data":` + data + "}"))
		if op != want || (want == "") != (err != nil) || (want != "" && id != "a") {
			t.Errorf("%s => %s %s %v", data, op, id, err)
		}
	}
}
