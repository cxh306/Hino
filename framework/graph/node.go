package graph

import (
	"errors"
	"strings"

	"hino/framework/runnable"
)

var (
	ErrInvalidNodeID = errors.New("invalid node ID")
	ErrNilComponent  = errors.New("node component is nil")
)

type NodeInput map[string]any

type Node struct {
	ID        string
	Component runnable.Runnable[NodeInput, any]
}

func NewNode(
	id string,
	component runnable.Runnable[NodeInput, any],
) (Node, error) {
	node := Node{
		ID:        id,
		Component: component,
	}

	if err := node.Validate(); err != nil {
		return Node{}, err
	}

	return node, nil
}

func (n Node) Validate() error {
	if n.ID == "" || strings.TrimSpace(n.ID) != n.ID {
		return ErrInvalidNodeID
	}

	if n.Component == nil {
		return ErrNilComponent
	}

	return nil
}
