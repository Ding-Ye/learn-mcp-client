package main

// StubProvider replays a scripted slice of ChatChunk slices. Each call
// to ChatStream pulls the next batch and emits it on a fresh channel.
// s05 replaces this with an HTTP-backed streaming provider.
type StubProvider struct {
	Scripts [][]ChatChunk
	cursor  int
}

func (s *StubProvider) ChatStream(_ []Message) <-chan ChatChunk {
	ch := make(chan ChatChunk)
	go func() {
		defer close(ch)
		if s.cursor >= len(s.Scripts) {
			ch <- ChatChunk{Done: true}
			return
		}
		batch := s.Scripts[s.cursor]
		s.cursor++
		for _, c := range batch {
			ch <- c
		}
	}()
	return ch
}
