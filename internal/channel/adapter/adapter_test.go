package adapter

import "testing"

// Pipeline: The lookup of an unknown channel names the channels there are.
func TestTheLookupOfAnUnknownChannelNamesTheChannelsThereAre(t *testing.T) {
	t.Parallel()
	channels := map[string]Adapter{"voice": {}, "chat": {Install: &Install{}}}
	if got, err := Named(channels, "chat"); err != nil || got.Install == nil {
		t.Errorf("the adapter named chat = %+v, %v; want the one the installer offers", got, err)
	}
	_, err := Named(channels, "fax")
	if want := `unknown channel "fax": one of chat, voice`; err == nil || err.Error() != want {
		t.Errorf("the adapter named fax: %v; want %s", err, want)
	}
}
