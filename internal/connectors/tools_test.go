package connectors

import (
	"encoding/json"
	"reflect"
	"testing"
)

// tool returns a tool at position named name in the state st.
func tool(position int, name string, st State) Tool {
	return Tool{
		Position: position, Name: name, Description: "Does " + name,
		InputSchema: json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`), State: st,
	}
}

func TestAMergeKeepsTheStateOfAnUnchangedToolAndAsksForANewOrChangedOne(t *testing.T) {
	t.Parallel()
	before := []Tool{tool(0, "x", Free), tool(1, "y", Free), tool(2, "z", Asks)}
	changed := tool(0, "y", Asks)
	changed.Description = "Does y better"

	got := merge(before, []Tool{changed, tool(1, "w", Asks), tool(2, "x", Asks)})

	want := merged{
		kept:  []Tool{changed, tool(1, "w", Asks), tool(2, "x", Free)},
		added: []string{"w"}, changed: []string{"y"}, gone: []string{"z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merge returned %+v, want %+v", got, want)
	}
}

func TestAMergeKeepsAChangedToolThatIsOffOff(t *testing.T) {
	t.Parallel()
	x, y := tool(0, "x", Asks), tool(1, "y", Asks)
	x.Description, y.Description = "Does x better", "Does y better"

	got := merge([]Tool{tool(0, "x", Off), tool(1, "y", Free)}, []Tool{x, y})

	x.State = Off
	if want := []Tool{x, y}; !reflect.DeepEqual(got.kept, want) {
		t.Fatalf("merge kept %+v, want %+v", got.kept, want)
	}
}

func TestAMergeKeepsAToolThatIsOffWhenItLeavesAndWhenItReturns(t *testing.T) {
	t.Parallel()
	before := []Tool{tool(0, "x", Off), tool(1, "y", Asks), tool(2, "z", Asks)}

	left := merge(before, []Tool{tool(0, "w", Asks), tool(1, "y", Asks)})

	if want := []Tool{tool(0, "w", Asks), tool(1, "y", Asks), tool(2, "x", Off)}; !reflect.DeepEqual(left.kept, want) {
		t.Fatalf("after x left the tools are %+v, want %+v", left.kept, want)
	}
	if want := []string{"z"}; !reflect.DeepEqual(left.gone, want) {
		t.Fatalf("after x left the tools gone are %v, want %v", left.gone, want)
	}
	back := tool(0, "x", Asks)
	back.Description = "Does x better"

	returned := merge(left.kept, []Tool{back, tool(1, "y", Asks)})

	back.State = Off
	if want := []Tool{back, tool(1, "y", Asks)}; !reflect.DeepEqual(returned.kept, want) {
		t.Fatalf("after x returned the tools are %+v, want %+v", returned.kept, want)
	}
}
