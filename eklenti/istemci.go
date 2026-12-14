package eklenti

import "github.com/lucian95511/and/pluginapi"

// istemci, DeltaX'in AND'ın eklenti API'sinden kullandığı kısımdır.
// *pluginapi.Client bunu karşılar; testler sahtesini kullanır.
type istemci interface {
	PollDM() ([]pluginapi.DMMsg, error)
	DMHistoryFrom(id string) ([]pluginapi.DMRecord, error)
	SendDM(peerID, message string) error
	SendDMQueued(peerID, message string) error
	SendFile(peerID, localPath string) error
	PollFile() ([]pluginapi.FileMsg, error)
	PollConsent() ([]pluginapi.FileConsentReq, error)
	RespondConsent(transferID string, accept bool) error
	Peers() ([]pluginapi.PeerInfo, error)
	// Eklenti P2P kanalı (katalog, bkz. katalog_ag.go); "p2p" izni gerekir.
	P2PJoin(channel string) error
	P2PPublish(channel string, payload []byte) error
	P2PSend(peerID, channel string, payload []byte) error
	P2PPoll(since uint64) ([]pluginapi.AppP2PMessage, uint64, error)
	// Kendi cihazlar kanalı (aynı kimliğin öbür cihazları, bkz.
	// cihaz_ag.go); API sürüm 6, "p2p" ve dosya için "file" izni gerekir.
	OwnDevices() (pluginapi.OwnDevice, []pluginapi.OwnDevice, error)
	OwnDeviceSend(device, channel string, payload []byte) error
	OwnDeviceSendFile(device, channel, localPath string) error
	OwnDevicePoll(since uint64) ([]pluginapi.OwnDeviceMessage, uint64, error)
}
