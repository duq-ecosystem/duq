package adapter

import "testing"

// Pipeline: The lookup of an unknown engine names the engines there are.
// Pipeline: An unknown engine is refused by name.
func TestTheLookupOfAnUnknownEngineNamesTheEnginesThereAre(t *testing.T) {
	t.Parallel()
	engines := map[string]Adapter{"vendor": {Runtime: true}, "provider": {}}
	if got, err := Named(engines, "vendor"); err != nil || !got.Runtime {
		t.Errorf("the adapter named vendor = %+v, %v; want the one with a runtime", got, err)
	}
	_, err := Named(engines, "gpt")
	if want := `unknown engine "gpt": one of provider, vendor`; err == nil || err.Error() != want {
		t.Errorf("the adapter named gpt: %v; want %s", err, want)
	}
}
