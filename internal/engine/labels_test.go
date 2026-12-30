package engine

import (
	"errors"
	"slices"
	"testing"
	"time"

	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waSyncAction"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/victor1mor/Zylpher/internal/domain"
)

func TestLabelPatches(t *testing.T) {
	known := domain.BusinessLabel{ID: "7", Revision: "v", Name: "Pedidos", Color: 4}
	change := domain.LabelChange{ID: "7", Revision: "v", Name: "  Resolvidos "}
	patch, err := labelPatch(known, change)
	if err != nil || patch.Type != appstate.WAPatchRegular || len(patch.Mutations) != 1 {
		t.Fatalf("rename: %+v %v", patch, err)
	}
	m := patch.Mutations[0]
	edit := m.Value.GetLabelEditAction()
	if !slices.Equal(m.Index, []string{appstate.IndexLabelEdit, "7"}) || edit.GetColor() != 4 || edit.GetName() != "Resolvidos" || edit.Deleted == nil || edit.GetDeleted() {
		t.Fatal("rename must preserve color and never delete")
	}
	for _, labeled := range []bool{true, false} {
		change = domain.LabelChange{ID: "7", Revision: "v", Chat: "111@g.us", Labeled: &labeled}
		patch, err = labelPatch(known, change)
		if err != nil || !slices.Equal(patch.Mutations[0].Index, []string{appstate.IndexLabelAssociationChat, "7", "111@g.us"}) || patch.Mutations[0].Value.GetLabelAssociationAction().GetLabeled() != labeled {
			t.Fatal("chat", err)
		}
		change.MessageID = "M"
		if _, err = labelPatch(known, change); !errors.Is(err, domain.ErrInvalidInput) {
			t.Fatal("cannot target a group message without author")
		}
		change.Chat = "222@lid"
		patch, err = labelPatch(known, change)
		if err != nil || !slices.Equal(patch.Mutations[0].Index, []string{appstate.IndexLabelAssociationMessage, "7", "222@lid", "M", "0", "0"}) || patch.Mutations[0].Value.GetLabelAssociationAction().GetLabeled() != labeled {
			t.Fatal("message", err)
		}
	}
	change.Revision = "stale"
	if _, err = labelPatch(known, change); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
	if _, err = labelPatch(domain.BusinessLabel{}, change); !errors.Is(err, domain.ErrConflict) {
		t.Fatal(err)
	}
}

func TestLabelBinding(t *testing.T) {
	w := newFakeServer(t).connect(t)
	session := domain.Session{Name: "default"}
	list := func() []domain.BusinessLabel {
		t.Helper()
		result, err := w.BusinessLabels(t.Context(), session, nil)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	event := func(id string, sec int64) *events.LabelEdit {
		return &events.LabelEdit{LabelID: id, Timestamp: time.Unix(sec, 0), Action: &waSyncAction.LabelEditAction{Name: proto.String("Pedidos"), Color: proto.Int32(1)}}
	}
	for i, modify := range []func(*waSyncAction.LabelEditAction){
		func(a *waSyncAction.LabelEditAction) { a.Type = waSyncAction.LabelEditAction_FAVORITES.Enum() },
		func(a *waSyncAction.LabelEditAction) { a.IsImmutable = proto.Bool(true) },
		func(a *waSyncAction.LabelEditAction) { a.PredefinedID = proto.Int32(5) },
		func(a *waSyncAction.LabelEditAction) { a.Color = nil },
		func(a *waSyncAction.LabelEditAction) { a.IsActive = proto.Bool(false) },
	} {
		e := event("2", int64(i+1))
		modify(e.Action)
		w.handleEvent(e)
	}
	if len(list()) != 0 {
		t.Fatal("read-only list exposed")
	}
	w.handleEvent(event("1", 1))
	result := list()
	if len(result) != 1 || result[0].Revision == "" {
		t.Fatal("missing observed label")
	}
	first := result[0].Revision
	w.handleEvent(event("1", 1))
	if list()[0].Revision != first {
		t.Fatal("replay changed revision")
	}
	deleted := event("1", 2)
	deleted.Action.Deleted = proto.Bool(true)
	w.handleEvent(deleted)
	w.handleEvent(event("1", 1))
	w.handleEvent(event("1", 2))
	if len(list()) != 0 {
		t.Fatal("deletion undone by delayed replay")
	}
	w.handleEvent(event("1", 3))
	if len(list()) != 1 {
		t.Fatal("later label ignored")
	}
	if err := w.pending.discard(); err != nil {
		t.Fatal(err)
	}
	if err := w.renewPendingChats(); err != nil {
		t.Fatal(err)
	}
	if len(list()) != 0 {
		t.Fatal("previous pairing labels exposed")
	}
	w.handleEvent(event("1", 1))
	if list()[0].Revision == first {
		t.Fatal("revision reused across pairings")
	}
	_, err := w.BusinessLabels(t.Context(), session, &domain.LabelChange{ID: "1", Revision: first, Name: "Other"})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatal("old pairing edit reached provider", err)
	}
}
