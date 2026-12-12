package compose

type GraphAddNodeOpt func(*graphNode)

func WithStatePreHandler[I, S any](
	handler StatePreHandler[I, S],
) GraphAddNodeOpt {
	h := newStateHandler[I, S](handler)

	return func(node *graphNode) {
		node.preHandler = h
	}
}

func WithStatePostHandler[O, S any](
	handler StatePostHandler[O, S],
) GraphAddNodeOpt {
	h := newStateHandler[O, S](handler)

	return func(node *graphNode) {
		node.postHandler = h
	}
}
