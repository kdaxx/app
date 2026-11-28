package app

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/kdaxx/container/v3"
)

type Before interface {
	Before() []reflect.Type
}
type After interface {
	After() []reflect.Type
}

type TypeIdentifier interface {
	Type(targetType reflect.Type) bool
}

type InitNode struct {
	// The type of this node; if nil, it is a Bean type.
	TypeIdentifier TypeIdentifier
	// Node Beans
	Bean *container.BeanDefinition
	// Provide multiple nodes preceding/following this node.
	SeqAttendant any
	// Node Name
	Name string

	Dependencies []*InitNode
}

const (
	unvisited uint8 = iota
	visiting
	visited
)

func DFSSort(nodes []*InitNode) ([]*InitNode, error) {
	err := buildInitializerGraph(nodes)
	if err != nil {
		return nil, err
	}
	return topoSortV2(nodes)
}

func buildInitializerGraph(nodes []*InitNode) error {

	findNodes := func(targetType reflect.Type) []*InitNode {

		var result []*InitNode

		for _, node := range nodes {

			if node.TypeIdentifier != nil {
				if node.TypeIdentifier.Type(targetType) {
					result = append(result, node)
				}
				continue
			}

			beanType := node.Bean.Type()

			// type implements
			if targetType.Kind() == reflect.Interface {

				if beanType.Implements(targetType) {
					result = append(result, node)
				}

				continue
			}
			// specify type
			if beanType == targetType {
				result = append(result, node)
			}
		}
		return result
	}

	// building dependencies route
	for _, node := range nodes {
		eager, ok := node.SeqAttendant.(Before)
		if ok {
			// node Before SeqAttendant
			// SeqAttendant -> node
			for _, targetType := range eager.Before() {
				targets := findNodes(targetType)
				if len(targets) == 0 {
					return fmt.Errorf(
						"%s InitializeBefore target %v not found",
						node.Name,
						targetType,
					)
				}
				for _, target := range targets {
					target.Dependencies = append(
						target.Dependencies,
						node,
					)
				}
			}
		}

		lazy, ok := node.SeqAttendant.(After)
		if ok {
			// node After SeqAttendant
			// node -> SeqAttendant
			for _, targetType := range lazy.After() {
				targets := findNodes(targetType)
				if len(targets) == 0 {
					return fmt.Errorf(
						"%s InitializeAfter target %v not found",
						node.Name,
						targetType,
					)
				}
				for _, target := range targets {
					node.Dependencies = append(
						node.Dependencies,
						target,
					)
				}
			}
		}

	}
	return nil
}

func topoSortV2(nodes []*InitNode) ([]*InitNode, error) {
	if len(nodes) == 0 {
		return nil, nil
	}

	// stack frame
	type frame struct {
		node      *InitNode
		nextIndex int
	}
	stack := make([]frame, 0, 16)
	state := make(map[*InitNode]uint8)
	order := make([]*InitNode, 0, len(nodes))

	for _, node := range nodes {
		if state[node] != unvisited {
			continue
		}

		state[node] = visiting
		stack = append(stack, frame{node: node})

		for len(stack) > 0 {
			top := &stack[len(stack)-1]

			// 所有后继节点均已处理完成 -> stack回调
			if top.nextIndex == len(top.node.Dependencies) {
				state[top.node] = visited
				order = append(order, top.node)
				stack = stack[:len(stack)-1]
				continue
			}

			// 否则处理且每次只处理一个后继节点
			next := top.node.Dependencies[top.nextIndex]
			top.nextIndex++

			switch state[next] {
			case unvisited:
				state[next] = visiting
				stack = append(stack, frame{
					node: next,
				})

			case visiting:
				// 仅在出现循环时查找循环起点
				start := len(stack) - 1

				for stack[start].node != next {
					start--
				}

				var sb strings.Builder
				sb.WriteString(
					"initializer dependency cycle detected:\n",
				)

				for i := start; i < len(stack); i++ {
					sb.WriteString(stack[i].node.Name)
					sb.WriteString(" -> ")
				}

				sb.WriteString(next.Name)

				return nil, errors.New(sb.String())

			case visited:
				continue
			}
		}
	}

	return order, nil
}

// deprecated
func topoSort(nodes []*InitNode) ([]*InitNode, error) {

	state := make(map[*InitNode]uint8)
	stack := make([]*InitNode, 0)
	stackIndex := make(map[*InitNode]int)
	order := make([]*InitNode, 0, len(nodes))
	var dfs func(*InitNode) error

	dfs = func(node *InitNode) error {

		state[node] = visiting

		stackIndex[node] = len(stack)

		stack = append(stack, node)

		for _, next := range node.Dependencies {

			switch state[next] {

			case unvisited:

				if err := dfs(next); err != nil {
					return err
				}

			case visiting:

				start := stackIndex[next]

				var sb strings.Builder

				sb.WriteString(
					"initializer dependency cycle detected:\n",
				)

				for i := start; i < len(stack); i++ {

					sb.WriteString(stack[i].Name)

					sb.WriteString(" -> ")
				}

				sb.WriteString(next.Name)

				return errors.New(sb.String())
			case visited:
				continue
			}
		}

		delete(stackIndex, node)

		stack = stack[:len(stack)-1]

		state[node] = visited

		order = append(order, node)

		return nil
	}

	for _, node := range nodes {

		if state[node] == unvisited {

			if err := dfs(node); err != nil {
				return nil, err
			}
		}
	}

	// reversed
	for i, j := 0, len(order)-1; i < j; i, j = i+1, j-1 {

		order[i], order[j] = order[j], order[i]
	}

	return order, nil
}
