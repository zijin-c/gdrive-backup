package main

import (
	"slices"
	"testing"

	"gbackup/internal/proto"
)

func TestSnapshotsToPrune(t *testing.T) {
	web := []string{"web-20261218-033000.tar.zst", "web-20261219-033000.tar.zst", "web-20261220-033000.tar.zst"}
	cases := []struct {
		name    string
		job     proto.JobSpec
		current string
		files   []string
		want    []string
	}{
		{"keeps newest", proto.JobSpec{Name: "web", KeepLast: 2}, web[2], web, web[:1]},
		{"renamed job drops the oldest, not the new one",
			proto.JobSpec{Name: "api", KeepLast: 3, PrunePrefixes: []string{"api", "web"}},
			"api-20261221-033000.tar.zst", append([]string{"api-20261221-033000.tar.zst"}, web...), web[:1]},
		{"other jobs and foreign files in the folder are left alone",
			proto.JobSpec{Name: "web", KeepLast: 3}, web[2],
			append([]string{"db-20200101-000000.tar.zst", "web-2-20200101-000000.tar.gz", "site.tar",
				"web-20200101-000000 (副本).tar.zst", "web-20200101-000000.tar.zst.sha256"}, web...), nil},
		{"never the snapshot just uploaded, even if the clock went back",
			proto.JobSpec{Name: "web", KeepLast: 1}, web[0], web, []string{web[1]}},
		{"keep_last 0 disables pruning", proto.JobSpec{Name: "web"}, web[2], web, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := snapshotsToPrune(&c.job, c.current, c.files); !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}
