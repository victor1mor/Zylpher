package engine

import (
	"github.com/victor1mor/Zylpher/internal/domain"
	"go.mau.fi/whatsmeow/types"
	"testing"
)

func TestChatPatches(t *testing.T) {
	group := types.NewJID("123", types.GroupServer)
	for _, enabled := range []bool{false, true} {
		for _, op := range []string{"mute", "unread", "pin", "star"} {
			change := domain.ChatChange{Chat: group.String(), Action: op, Enabled: &enabled}
			if op == "star" {
				change.ID = "fictional"
				change.Sender = "12345@lid"
			}
			patch, err := chatPatch(group, change)
			if err != nil || len(patch.Mutations) == 0 {
				t.Fatalf("%s: %v", op, err)
			}
			m := patch.Mutations[0]
			if m.Index[1] != group.String() {
				t.Fatalf("wrong chat for %s", op)
			}
			switch op {
			case "mute":
				if m.Value.GetMuteAction().GetMuted() != enabled {
					t.Fatal(op)
				}
			case "pin":
				if m.Value.GetPinAction().GetPinned() != enabled {
					t.Fatal(op)
				}
			case "unread":
				if m.Value.GetMarkChatAsReadAction().GetRead() == enabled {
					t.Fatal(op)
				}
			case "star":
				if m.Value.GetStarAction().GetStarred() != enabled || m.Index[len(m.Index)-1] != "12345@lid" {
					t.Fatal(op, m.Index)
				}
			}
		}
	}
}
