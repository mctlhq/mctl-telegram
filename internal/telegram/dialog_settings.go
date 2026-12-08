package telegram

import (
	"context"
	"fmt"
	"math"

	gotdtelegram "github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// SetDialogSetting applies one explicit archive or notification state.
func SetDialogSetting(ctx context.Context, c *gotdtelegram.Client, peer, action string, cache *PeerCache, userID int64) error {
	inputPeer, err := ResolvePeerCached(ctx, c, peer, cache, userID)
	if err != nil {
		return fmt.Errorf("resolve peer: %w", err)
	}
	return setDialogSetting(ctx, c.API(), inputPeer, action)
}

type dialogSettingsInvoker interface {
	FoldersEditPeerFolders(context.Context, []tg.InputFolderPeer) (tg.UpdatesClass, error)
	AccountUpdateNotifySettings(context.Context, *tg.AccountUpdateNotifySettingsRequest) (bool, error)
}

func setDialogSetting(ctx context.Context, api dialogSettingsInvoker, peer tg.InputPeerClass, action string) error {
	switch action {
	case "archive", "unarchive":
		folderID := 0
		if action == "archive" {
			folderID = 1
		}
		if _, err := api.FoldersEditPeerFolders(ctx, []tg.InputFolderPeer{{Peer: peer, FolderID: folderID}}); err != nil {
			return fmt.Errorf("edit peer folder: %w", err)
		}
	case "mute", "unmute":
		var settings tg.InputPeerNotifySettings
		until := 0
		if action == "mute" {
			until = math.MaxInt32
		} else {
			// list_dialogs also counts an explicit silent flag as muted.
			settings.SetSilent(false)
		}
		settings.SetMuteUntil(until)
		ok, err := api.AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
			Peer:     &tg.InputNotifyPeer{Peer: peer},
			Settings: settings,
		})
		if err != nil {
			return fmt.Errorf("update peer notification settings: %w", err)
		}
		if !ok {
			return fmt.Errorf("Telegram refused to update peer notification settings")
		}
	default:
		return fmt.Errorf("invalid dialog action")
	}
	return nil
}
