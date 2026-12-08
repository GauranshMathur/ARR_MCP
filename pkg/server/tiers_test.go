package server

import (
	"context"
	"testing"

	"github.com/GauranshMathur/ARR_MCP/pkg/config"
)

// A tool that loses state with no way back must be gated as destructive, or the
// default confirmScope=destructive would let it run unprompted.
//
//   - qbittorrent_remove_tags strips tags from torrents, and with no tags given strips
//     every tag they carry; the old tags are not recorded anywhere.
//   - bazarr_modify_subtitle rewrites the subtitle file in place, so a bad result means
//     downloading it again.
//   - suggestarr_remove_blacklist_entry drops a blacklist entry that returns only by blacklisting a
//     fresh suggestion; suggestarr_run_request_expiry declines Seerr requests;
//     suggestarr_run_cleanup deletes media files; suggestarr_update_cleanup_settings can let the
//     schedule do that unattended.
//   - suggestarr_delete_user removes an account with its sessions, API keys and
//     links; nothing restores it.
//
// The same gate covers tools that hand out access, because that default would
// otherwise let a model create an administrator, or promote a user to one,
// without anyone being asked: suggestarr_create_user, suggestarr_update_user and
// suggestarr_set_user_permissions.
func TestStateLosingToolsAreGatedAsDestructive(t *testing.T) {
	qbit, _ := fakeQBitServer(t, `[]`)
	baz, _ := fakeArr(t, `{"data":[]}`)
	sg, _ := suggestarrUpstream(t, nil)

	cases := []struct {
		tool string
		cfg  *config.Config
	}{
		{"qbittorrent_remove_tags", qbitCfg(qbit.URL, permsFull)},
		{"bazarr_modify_subtitle", bazarrCfg(baz.URL, permsFull)},
		{"suggestarr_remove_blacklist_entry", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_run_request_expiry", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_update_cleanup_settings", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_run_cleanup", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_delete_user", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_create_user", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_update_user", suggestarrCfg(sg.URL, permsFull)},
		{"suggestarr_set_user_permissions", suggestarrCfg(sg.URL, permsFull)},
	}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			cs := connect(t, tc.cfg)
			res, err := cs.ListTools(context.Background(), nil)
			if err != nil {
				t.Fatalf("ListTools: %v", err)
			}
			for _, tool := range res.Tools {
				if tool.Name != tc.tool {
					continue
				}
				if tool.Annotations == nil || tool.Annotations.DestructiveHint == nil || !*tool.Annotations.DestructiveHint {
					t.Errorf("%s annotations = %+v, want a destructive hint", tc.tool, tool.Annotations)
				}
				return
			}
			t.Fatalf("%s not advertised", tc.tool)
		})
	}
}
