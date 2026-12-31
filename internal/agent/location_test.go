package agent

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/duq-ecosystem/duq/internal/approval"
	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/channel/channeltest"
	"github.com/duq-ecosystem/duq/internal/engine"
	"github.com/duq-ecosystem/duq/internal/engine/enginetest"
	"github.com/duq-ecosystem/duq/internal/identity"
	"github.com/duq-ecosystem/duq/internal/identity/identitytest"
	"github.com/duq-ecosystem/duq/internal/tools"
	"github.com/duq-ecosystem/duq/internal/tools/toolstest"
)

type stubGeocoder struct {
	reverseFn func(ctx context.Context, lat, lon float64) (string, string, error)
	forwardFn func(ctx context.Context, query string) (identity.Location, error)
}

func (s stubGeocoder) Reverse(ctx context.Context, lat, lon float64) (string, string, error) {
	if s.reverseFn != nil {
		return s.reverseFn(ctx, lat, lon)
	}
	return "", "", errors.New("no reverse match")
}

func (s stubGeocoder) Forward(ctx context.Context, query string) (identity.Location, error) {
	if s.forwardFn != nil {
		return s.forwardFn(ctx, query)
	}
	return identity.Location{}, errors.New("no forward match")
}

// Pipeline: Telegram location pins start an owner turn while live location edits update silently
func TestPipelineTelegramLocationPinsStartAnOwnerTurnWhileLiveLocationEditsUpdateSilently(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("telegram")
		richCh := groupRichDraftChoicesChannel{ch}.richView()
		ids, p := allowlistParts(t, richCh)
		if err := ids.PutChat(t.Context(), identity.ChatPolicy{
			Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup,
			Status: identity.ChatStatusAllowed, Title: "Friends", RequireMention: false,
		}); err != nil {
			t.Fatal(err)
		}

		reverseCalls := 0
		p.Geocoder = stubGeocoder{
			reverseFn: func(_ context.Context, lat, _ float64) (string, string, error) {
				reverseCalls++
				if lat < -30 {
					return "Buenos Aires, Argentina", "America/Argentina/Buenos_Aires", nil
				}
				return "São Paulo, Brazil", "America/Sao_Paulo", nil
			},
		}

		var seenInputs []string
		p.Engine = enginetest.New(func(_ context.Context, req engine.Request) (engine.Reply, error) {
			seenInputs = append(seenInputs, req.Messages[len(req.Messages)-1].Text())
			return engine.Reply{Message: assistant("Location saved.")}, nil
		})

		a := started(t, p)
		runCtx, stop := context.WithCancel(t.Context())
		defer stop()
		done := make(chan error, 1)
		go func() { done <- a.Run(runCtx) }()
		synctest.Wait()

		// 1. Non-owner location pin in allowed group must NOT overwrite owner location.
		say(t, ch, channel.Inbound{
			ID: "g-stranger-pin", Sender: "9999", SenderName: "Bob", Address: "-1001", ChatKind: "group", Addressed: true,
			Location: &channel.LocationInfo{Latitude: 48.8566, Longitude: 2.3522},
		})
		synctest.Wait()
		ownerUser, _, ownerOK, ownerErr := ids.Owner(t.Context())
		if ownerErr != nil || !ownerOK {
			t.Fatalf("Owner() = (%v, %v)", ownerOK, ownerErr)
		}
		if _, ok, err := ids.GetLocation(t.Context(), ownerUser.ID); err != nil || ok {
			t.Fatalf("non-owner pin mutated owner location: ok=%v err=%v", ok, err)
		}

		// 2. Owner sends initial Telegram location pin in DM -> enriches place & timezone, stores fix, starts 1 turn.
		say(t, ch, channel.Inbound{
			ID: "dm-pin-1", Sender: owner, Address: owner,
			Location: &channel.LocationInfo{Latitude: -23.5505, Longitude: -46.6333, AccuracyMeters: 12, Live: true},
		})
		synctest.Wait()

		loc1, ok1, err := ids.GetLocation(t.Context(), ownerUser.ID)
		if err != nil || !ok1 || loc1.Place != "São Paulo, Brazil" || loc1.Timezone != "America/Sao_Paulo" || loc1.Source != "telegram_live" {
			t.Fatalf("stored loc1 = (%+v, %v, %v)", loc1, ok1, err)
		}
		if len(seenInputs) != 2 || !strings.Contains(seenInputs[1], "[owner location: São Paulo, Brazil") || !strings.Contains(seenInputs[1], "[location shared: São Paulo, Brazil") {
			t.Fatalf("seenInputs after owner pin = %+v", seenInputs)
		}

		// 3. Periodic edited_message live-location ticks update coordinates silently without starting new turns
		// and reuse Place/Timezone within 500m without extra Reverse calls.
		callsBeforeLiveEdit := reverseCalls
		say(t, ch, channel.Inbound{
			ID: "dm-pin-1/live:2", Sender: owner, Address: owner,
			Location: &channel.LocationInfo{Latitude: -23.5508, Longitude: -46.6335, AccuracyMeters: 8, Live: true, LiveEdit: true},
		})
		synctest.Wait()

		loc2, ok2, err := ids.GetLocation(t.Context(), ownerUser.ID)
		if err != nil || !ok2 || loc2.Latitude != -23.5508 || loc2.Longitude != -46.6335 || loc2.Place != "São Paulo, Brazil" {
			t.Fatalf("stored loc2 after live edit = (%+v, %v, %v)", loc2, ok2, err)
		}
		if len(seenInputs) != 2 {
			t.Fatalf("live edit unexpectedly started a turn: len(seenInputs)=%d", len(seenInputs))
		}
		if reverseCalls != callsBeforeLiveEdit {
			t.Errorf("nearby live edit called Reverse %d -> %d; want 0 extra calls within 500m", callsBeforeLiveEdit, reverseCalls)
		}

		stop()
		if runErr := <-done; runErr != nil {
			t.Fatalf("Run() = %v", runErr)
		}
	})
}

// Pipeline: Owner location tool geocodes queries and coordinates and remains hidden from non-owners
func TestPipelineOwnerLocationToolGeocodesQueriesAndCoordinatesAndRemainsHiddenFromNonOwners(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ch := channeltest.New("telegram")
		richCh := groupRichDraftChoicesChannel{ch}.richView()
		ids, p := allowlistParts(t, richCh)
		if err := ids.PutChat(t.Context(), identity.ChatPolicy{
			Channel: "telegram", Address: "-1001", Kind: identity.ChatKindGroup,
			Status: identity.ChatStatusAllowed, Title: "Friends", RequireMention: false,
		}); err != nil {
			t.Fatal(err)
		}

		geo := stubGeocoder{
			forwardFn: func(_ context.Context, query string) (identity.Location, error) {
				if strings.Contains(strings.ToLower(query), "buenos") {
					return identity.Location{
						Latitude:  -34.6037,
						Longitude: -58.3816,
						Place:     "Buenos Aires, Argentina",
						Timezone:  "America/Argentina/Buenos_Aires",
					}, nil
				}
				return identity.Location{}, errors.New("unknown city")
			},
			reverseFn: func(_ context.Context, _, _ float64) (string, string, error) {
				return "Curitiba, Brazil", "America/Sao_Paulo", nil
			},
		}
		p.Geocoder = geo

		chatAction, err := NewChatAction(1024)
		if err != nil {
			t.Fatal(err)
		}
		locTool, err := NewOwnerLocation(ids, ids, geo)
		if err != nil {
			t.Fatal(err)
		}
		p.ChatTools = []tools.Tool{chatAction}
		src := toolstest.New()
		src.Add(chatAction, chatAction.Call)
		src.Add(locTool, locTool.Call)
		p.Gate = approval.NewGate(src)

		var (
			unsetGetRes, querySetRes, coordSetRes, clearRes tools.Result
			nonOwnerToolNames                               []string
			nonOwnerCallRes                                 tools.Result
			secondTurnFirstMsg, secondTurnLastMsg           string
		)
		step := 0
		p.Engine = enginetest.New(func(ctx context.Context, req engine.Request) (engine.Reply, error) {
			step++
			switch step {
			case 1:
				var callErr error
				unsetGetRes, callErr = req.Tools.Call(ctx, "owner_location", json.RawMessage(`{"action":"get"}`))
				if callErr != nil {
					return engine.Reply{}, callErr
				}
				querySetRes, callErr = req.Tools.Call(ctx, "owner_location", json.RawMessage(`{"action":"set","query":"Buenos Aires"}`))
				if callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: assistant("Saved BA.")}, nil
			case 2:
				secondTurnFirstMsg = req.Messages[0].Text()
				secondTurnLastMsg = req.Messages[len(req.Messages)-1].Text()
				var callErr error
				coordSetRes, callErr = req.Tools.Call(ctx, "owner_location", json.RawMessage(`{"action":"set","latitude":-25.4284,"longitude":-49.2733}`))
				if callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: assistant("Saved Curitiba.")}, nil
			case 3:
				listed, listErr := req.Tools.List(ctx)
				if listErr != nil {
					return engine.Reply{}, listErr
				}
				for _, tl := range listed {
					nonOwnerToolNames = append(nonOwnerToolNames, tl.Name)
				}
				var callErr error
				nonOwnerCallRes, callErr = req.Tools.Call(ctx, "owner_location", json.RawMessage(`{"action":"get"}`))
				if callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: assistant("Hi participant.")}, nil
			case 4:
				var callErr error
				clearRes, callErr = req.Tools.Call(ctx, "owner_location", json.RawMessage(`{"action":"clear"}`))
				if callErr != nil {
					return engine.Reply{}, callErr
				}
				return engine.Reply{Message: assistant("Cleared.")}, nil
			default:
				return engine.Reply{Message: assistant("ok")}, nil
			}
		})

		a := started(t, p)
		runCtx, stop := context.WithCancel(t.Context())
		defer stop()
		done := make(chan error, 1)
		go func() { done <- a.Run(runCtx) }()
		synctest.Wait()

		// Step 1: Owner turn reads unset -> sets by query.
		say(t, ch, channel.Inbound{ID: "m1", Sender: owner, Address: owner, Text: "I moved to Buenos Aires"})
		synctest.Wait()

		// Step 2: Second owner turn sees [owner location: Buenos Aires...] ONLY on active last message (prompt-cache safe on message 0!).
		say(t, ch, channel.Inbound{ID: "m2", Sender: owner, Address: owner, Text: "Now Curitiba"})
		synctest.Wait()

		// Step 3: Non-owner group participant turn cannot see or call owner_location.
		say(t, ch, channel.Inbound{ID: "g1", Sender: "8888", SenderName: "Alice", Address: "-1001", ChatKind: "group", Addressed: true, Text: "Where is Danny?"})
		synctest.Wait()

		// Step 4: Trigger turn has full owner_location access and clears it.
		if err := a.Trigger(t.Context(), "trig:loc-1", TriggerInput{ID: "t1", Name: "morning-brief", Prompt: "Clear location"}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		if unsetGetRes.IsError || !strings.Contains(unsetGetRes.Content, `"known":false`) {
			t.Errorf("unsetGetRes = %+v; want known=false", unsetGetRes)
		}
		if querySetRes.IsError || !strings.Contains(querySetRes.Content, `"Buenos Aires, Argentina"`) || !strings.Contains(querySetRes.Content, `"America/Argentina/Buenos_Aires"`) {
			t.Errorf("querySetRes = %+v", querySetRes)
		}
		if strings.Contains(secondTurnFirstMsg, "[owner location:") {
			t.Errorf("historical prompt-cached message 0 mutated with owner location: %q", secondTurnFirstMsg)
		}
		if !strings.Contains(secondTurnLastMsg, "[owner location: Buenos Aires, Argentina") {
			t.Errorf("active turn last message missing [owner location: ...]: %q", secondTurnLastMsg)
		}
		if coordSetRes.IsError || !strings.Contains(coordSetRes.Content, `"Curitiba, Brazil"`) {
			t.Errorf("coordSetRes = %+v", coordSetRes)
		}
		if slices.Contains(nonOwnerToolNames, "owner_location") {
			t.Errorf("non-owner tools unexpectedly included owner_location: %v", nonOwnerToolNames)
		}
		if !nonOwnerCallRes.IsError || !strings.Contains(nonOwnerCallRes.Content, `unknown tool "owner_location"`) {
			t.Errorf("non-owner owner_location call = %+v; want unknown tool error", nonOwnerCallRes)
		}
		if clearRes.IsError || !strings.Contains(clearRes.Content, `"cleared":true`) {
			t.Errorf("clearRes = %+v", clearRes)
		}

		stop()
		if runErr := <-done; runErr != nil {
			t.Fatalf("Run() = %v", runErr)
		}
	})
}

func TestOwnerLocationToolValidationErrors(t *testing.T) {
	t.Parallel()
	if _, err := NewOwnerLocation(nil, identitytest.New(), nil); err == nil {
		t.Fatal("expected error for nil identity")
	}
	if _, err := NewOwnerLocation(identitytest.New(), nil, nil); err == nil {
		t.Fatal("expected error for nil locations")
	}
	ids := identitytest.New()
	noOwnerTool, err := NewOwnerLocation(ids, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := noOwnerTool.Call(t.Context(), json.RawMessage(`{"action":"get"}`)); !errors.Is(err, errNoOwner) {
		t.Fatalf("Call without paired owner = %v; want errNoOwner", err)
	}
	if err := ids.PairOwner(t.Context(), identity.Account{Channel: "telegram", ExternalID: "42", Address: "42"}); err != nil {
		t.Fatal(err)
	}
	geo := stubGeocoder{
		forwardFn: func(_ context.Context, query string) (identity.Location, error) {
			if query == "OverrideCity" {
				return identity.Location{Latitude: 10, Longitude: 20, Place: "Orig", Timezone: "UTC"}, nil
			}
			return identity.Location{}, errors.New("not found")
		},
	}
	tl, err := NewOwnerLocation(ids, ids, geo)
	if err != nil {
		t.Fatal(err)
	}
	noGeoTool, err := NewOwnerLocation(ids, ids, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res, callErr := noGeoTool.Call(t.Context(), json.RawMessage(`{"action":"set","query":"London"}`)); callErr != nil || !res.IsError {
		t.Errorf("noGeoTool query set = (%+v, %v); want IsError=true", res, callErr)
	}
	for _, badJSON := range []string{
		`not-json`,
		`{"action":"fly"}`,
		`{"action":"set"}`,
		`{"action":"set","latitude":10}`,
		`{"action":"set","query":"Unknown"}`,
		`{"action":"set","latitude":99,"longitude":0}`,
		`{"action":"set","latitude":10,"longitude":20,"timezone":"Mars/Base"}`,
	} {
		res, callErr := tl.Call(t.Context(), json.RawMessage(badJSON))
		if callErr != nil || !res.IsError {
			t.Errorf("Call(%s) = (%+v, %v); want IsError=true", badJSON, res, callErr)
		}
	}
	res, callErr := tl.Call(t.Context(), json.RawMessage(`{"action":"set","query":"OverrideCity","accuracy_meters":15,"place":"Custom Place","timezone":"America/Sao_Paulo"}`))
	if callErr != nil || res.IsError || !strings.Contains(res.Content, `"Custom Place"`) || !strings.Contains(res.Content, `"America/Sao_Paulo"`) || !strings.Contains(res.Content, `"accuracy_meters":15`) {
		t.Fatalf("override set = (%+v, %v)", res, callErr)
	}
	if got := formatVenueLabel("Cafe", "Main St"); got != "Cafe, Main St" {
		t.Errorf("formatVenueLabel(both) = %q", got)
	}
	if got := formatVenueLabel("Cafe", ""); got != "Cafe" {
		t.Errorf("formatVenueLabel(title) = %q", got)
	}
	if got := formatVenueLabel("", "Main St"); got != "Main St" {
		t.Errorf("formatVenueLabel(addr) = %q", got)
	}
	captioned := formatInboundLocationText("Here right now", &channel.LocationInfo{Latitude: 1, Longitude: 2, Title: "Hub"}, identity.Location{}, false)
	if !strings.Contains(captioned, "Hub") || !strings.HasSuffix(captioned, "\nHere right now") {
		t.Errorf("formatInboundLocationText(caption) = %q", captioned)
	}
}
