package telegram

import (
	"context"
	"errors"
	"math"
	"testing"

	"github.com/gotd/td/tg"
)

type dialogSettingsFake struct {
	folders []tg.InputFolderPeer
	notify  *tg.AccountUpdateNotifySettingsRequest
	ok      bool
	err     error
}

func (f *dialogSettingsFake) FoldersEditPeerFolders(_ context.Context, folders []tg.InputFolderPeer) (tg.UpdatesClass, error) {
	f.folders = folders
	return nil, f.err
}

func (f *dialogSettingsFake) AccountUpdateNotifySettings(_ context.Context, notify *tg.AccountUpdateNotifySettingsRequest) (bool, error) {
	f.notify = notify
	return f.ok, f.err
}

func TestDialogSettingRPC(t *testing.T) {
	peer := &tg.InputPeerUser{}
	for action, folder := range map[string]int{"archive": 1, "unarchive": 0} {
		t.Run(action, func(t *testing.T) {
			api := &dialogSettingsFake{}
			if err := setDialogSetting(context.Background(), api, peer, action); err != nil {
				t.Fatal(err)
			}
			if len(api.folders) != 1 || api.folders[0].Peer != peer || api.folders[0].FolderID != folder || api.notify != nil {
				t.Fatalf("wrong archive request: %+v", api)
			}
		})
	}
	for action, until := range map[string]int{"mute": math.MaxInt32, "unmute": 0} {
		t.Run(action, func(t *testing.T) {
			api := &dialogSettingsFake{ok: true}
			if err := setDialogSetting(context.Background(), api, peer, action); err != nil {
				t.Fatal(err)
			}
			if api.notify == nil {
				t.Fatal("notification request missing")
			}
			target, ok := api.notify.Peer.(*tg.InputNotifyPeer)
			if !ok || target.Peer != peer {
				t.Fatalf("wrong notification target: %+v", api.notify.Peer)
			}
			silent, specified := api.notify.Settings.GetSilent()
			if silent || specified != (action == "unmute") {
				t.Fatalf("wrong silent flag: %v, specified=%v", silent, specified)
			}
			got, present := api.notify.Settings.GetMuteUntil()
			if !present || got != until || len(api.folders) != 0 {
				t.Fatalf("wrong notification settings: %+v", api)
			}
		})
	}
	rpcErr := errors.New("RPC failed")
	for _, action := range []string{"archive", "mute"} {
		if err := setDialogSetting(context.Background(), &dialogSettingsFake{err: rpcErr}, peer, action); !errors.Is(err, rpcErr) {
			t.Errorf("%s did not propagate the Telegram error: %v", action, err)
		}
	}
	if err := setDialogSetting(context.Background(), &dialogSettingsFake{}, peer, "unmute"); err == nil {
		t.Error("Telegram false result was accepted")
	}
}
