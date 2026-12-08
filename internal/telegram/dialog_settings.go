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
	AccountGetNotifySettings(context.Context, tg.InputNotifyPeerClass) (*tg.PeerNotifySettings, error)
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
		target := &tg.InputNotifyPeer{Peer: peer}
		// The update replaces the chat's settings, so the others are read
		// first and sent back. A failed read writes nothing.
		current, err := api.AccountGetNotifySettings(ctx, target)
		if err != nil {
			return fmt.Errorf("read peer notification settings: %w", err)
		}
		settings := keptNotifySettings(current)
		if action == "mute" {
			settings.SetMuteUntil(math.MaxInt32)
		} else {
			settings.SetMuteUntil(0)
			// list_dialogs also counts the silent flag as muted, so unmute
			// clears it where it is set.
			if silent, ok := settings.GetSilent(); ok && silent {
				settings.SetSilent(false)
			}
		}
		ok, err := api.AccountUpdateNotifySettings(ctx, &tg.AccountUpdateNotifySettingsRequest{
			Peer:     target,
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

// keptNotifySettings carries a chat's own settings into an update. The input
// form has one sound where Telegram stores one per platform: this client is
// neither iOS nor Android, so it keeps the "other" one.
func keptNotifySettings(current *tg.PeerNotifySettings) tg.InputPeerNotifySettings {
	var in tg.InputPeerNotifySettings
	if v, ok := current.GetShowPreviews(); ok {
		in.SetShowPreviews(v)
	}
	if v, ok := current.GetSilent(); ok {
		in.SetSilent(v)
	}
	if v, ok := current.GetOtherSound(); ok {
		in.SetSound(v)
	}
	if v, ok := current.GetStoriesMuted(); ok {
		in.SetStoriesMuted(v)
	}
	if v, ok := current.GetStoriesHideSender(); ok {
		in.SetStoriesHideSender(v)
	}
	if v, ok := current.GetStoriesOtherSound(); ok {
		in.SetStoriesSound(v)
	}
	return in
}
