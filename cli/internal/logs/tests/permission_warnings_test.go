package logstests

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dahl-jar/jobranger/cli/internal/logs"
	privatefiles "github.com/dahl-jar/jobranger/cli/internal/private-files"
)

func TestShouldReportTightenedPermissions(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		change privatefiles.Tightened
		want   string
	}{
		{
			name:   "should report a file",
			change: privatefiles.Tightened{Name: "jobranger.db"},
			want:   `{"ts":"2026-12-28T14:15:33\u002B00:00","level":"warning","logger":"logs.permissionsTightened","event":"paths.private_file.tightened","run_id":null,"file":"jobranger.db"}` + "\n",
		},
		{
			name:   "should report a folder",
			change: privatefiles.Tightened{Name: strings.Repeat("a", 63) + "\U00010000", Folder: true},
			want:   `{"ts":"2026-12-28T14:15:33\u002B00:00","level":"warning","logger":"logs.permissionsTightened","event":"paths.private_dir.tightened","run_id":null,"dir":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa�"}` + "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			writer := logs.New(dir, fixedTime)
			var report privatefiles.Report = writer.PermissionsTightened

			report(tc.change)

			wantDay(t, filepath.Join(dir, today), tc.want)
		})
	}
}
