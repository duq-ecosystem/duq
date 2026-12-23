package claude

import (
	"sync"

	"github.com/duq-ecosystem/duq/internal/dialog"
)

// joining is the messages that join a call of the CLI. One goroutine writes them to its input, from the moment the CLI
// has taken the message that began the call: a call in a session the CLI does not have ends before it, with every
// message left for the call that replaces it.
type joining struct {
	cli      *cli
	messages <-chan dialog.Message
	writing  sync.WaitGroup
	stop     chan struct{}

	mu sync.Mutex
	// begun is set once the CLI has taken the message that began the call.
	begun bool
	// written counts the messages written, and read those of them the CLI has taken.
	written, read int
	// ended is set once the call has its answer: nothing is written any more.
	ended bool
}

// taken records that the CLI took n messages of its input. The first message it takes is the one that began the call.
func (j *joining) taken(n int) {
	if n == 0 {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.begun {
		j.read += n
		return
	}
	j.begun = true
	j.writing.Go(j.write)
}

// write writes the messages to the CLI until no more come or the call ends. A message that cannot be written is not
// read, and neither is one after it: the CLI has closed its input, and the end of its output tells why.
func (j *joining) write() {
	for {
		select {
		case m, open := <-j.messages:
			if !open || !j.send(m.Text()) {
				return
			}
		case <-j.stop:
			return
		}
	}
}

// send writes the text as one message, unless the call has ended, and reports whether it did.
func (j *joining) send(text string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.ended || j.cli.send(text) != nil {
		return false
	}
	j.written++
	return true
}

// end ends the call at a result when the CLI has taken every message written, and returns how many they are; a message
// it has not taken yet is answered by the next result.
func (j *joining) end() (int, bool) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ended = j.read == j.written
	return j.read, j.ended
}

// close waits until nothing is written any more.
func (j *joining) close() {
	close(j.stop)
	j.writing.Wait()
}
