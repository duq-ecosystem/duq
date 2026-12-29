package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/duq-ecosystem/duq/internal/tools"
)

// partTool is the name of the bridge's own tool, which gives a later part of a result.
const partTool = "result_part"

// partNote is the format of the line that ends a part before the last: its number, how many there are, and the
// arguments that give the next one.
const partNote = "\n[part %d of %d of this result; for the next one call " + partTool + ` with {"result":%d,"part":%d}]`

// noteBytes is room for the longest partNote: its text and four numbers.
const noteBytes = len(partNote) + 4*20

// parting describes partTool to the model.
func parting() tools.Tool {
	return tools.Tool{
		Name: partTool,
		Description: "Gives another part of a long result of a tool. A result too long for one answer ends with a line " +
			"that says so and names the arguments of its next part. Results are kept until your answer.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"result":{"type":"integer","description":"The number of the result, as its line names it"},` +
			`"part":{"type":"integer","description":"The number of the part, from 1"}},"required":["result","part"]}`),
	}
}

// given returns the result as the runtime gives it to the model whole: as it is within limit bytes, otherwise its
// first part, with the others kept for partTool.
func (st *step) given(res tools.Result, limit int) tools.Result {
	if len(res.Content) <= limit {
		return res
	}
	chunks := split(res.Content, limit-noteBytes)
	st.longMu.Lock()
	st.long = append(st.long, chunks)
	text := st.part(len(st.long), 1)
	st.longMu.Unlock()
	return tools.Result{Content: text, Blobs: res.Blobs, IsError: res.IsError}
}

// again returns the part of a long result that the arguments of a call of partTool name.
func (st *step) again(args json.RawMessage) tools.Result {
	var asked struct {
		Result int `json:"result"`
		Part   int `json:"part"`
	}
	if err := json.Unmarshal(args, &asked); err != nil {
		return tools.Result{Content: "result and part are whole numbers: " + err.Error(), IsError: true}
	}
	st.longMu.Lock()
	defer st.longMu.Unlock()
	if asked.Result < 1 || asked.Result > len(st.long) || asked.Part < 1 || asked.Part > len(st.long[asked.Result-1]) {
		return tools.Result{Content: "There is no part " + strconv.Itoa(asked.Part) + " of a result " + strconv.Itoa(asked.Result) +
			". Results are kept until the answer they were read for: call the tool again.", IsError: true}
	}
	return tools.Result{Content: st.part(asked.Result, asked.Part)}
}

// part returns the part, counted from 1, of the long result, counted from 1, with the line that names the next one.
func (st *step) part(result, part int) string {
	parts := st.long[result-1]
	if part == len(parts) {
		return parts[part-1]
	}
	return parts[part-1] + fmt.Sprintf(partNote, part, len(parts), result, part+1)
}

// split cuts the text into parts of at most size bytes, after the last end of a line in the second half of a part, or
// else between characters.
func split(text string, size int) []string {
	var parts []string
	for len(text) > size {
		at := strings.LastIndexByte(text[:size], '\n') + 1
		if at <= size/2 {
			at = size
			for at > size-utf8.UTFMax && !utf8.RuneStart(text[at]) {
				at--
			}
		}
		parts = append(parts, text[:at])
		text = text[at:]
	}
	return append(parts, text)
}
