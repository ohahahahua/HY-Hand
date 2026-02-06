package dsl

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// Generator DSL 生成器
type Generator struct {
	version string
}

// NewGenerator 创建 DSL 生成器
func NewGenerator() *Generator {
	return &Generator{
		version: "0.5.0",
	}
}

// WorkflowDSL 工作流 DSL 结构
type WorkflowDSL struct {
	Version      string                 `yaml:"version"`
	Kind         string                 `yaml:"kind"`
	App          AppInfo                `yaml:"app"`
	Workflow     WorkflowInfo           `yaml:"workflow"`
	Dependencies map[string]interface{} `yaml:"dependencies,omitempty"`
}

// AppInfo 应用信息
type AppInfo struct {
	Name           string `yaml:"name"`
	Mode           string `yaml:"mode"`
	Description    string `yaml:"description,omitempty"`
	Icon           string `yaml:"icon,omitempty"`
	IconBackground string `yaml:"icon_background,omitempty"`
}

// WorkflowInfo 工作流信息
type WorkflowInfo struct {
	Graph                WorkflowGraph          `yaml:"graph"`
	Features             map[string]interface{} `yaml:"features,omitempty"`
	EnvironmentVariables []EnvironmentVariable  `yaml:"environment_variables,omitempty"`
}

// WorkflowGraph 工作流图
type WorkflowGraph struct {
	Nodes []Node                   `yaml:"nodes"`
	Edges []Edge                   `yaml:"edges"`
}

// Node 节点定义
type Node struct {
	ID       string                 `yaml:"id"`
	Type     string                 `yaml:"type"`
	Position Position               `yaml:"position"`
	Data     map[string]interface{} `yaml:"data"`
}

// Edge 边定义
type Edge struct {
	ID           string `yaml:"id"`
	Source       string `yaml:"source"`
	Target       string `yaml:"target"`
	SourceHandle string `yaml:"sourceHandle,omitempty"`
	TargetHandle string `yaml:"targetHandle,omitempty"`
}

// Position 位置信息
type Position struct {
	X float64 `yaml:"x"`
	Y float64 `yaml:"y"`
	Zoom float64 `yaml:"zoom,omitempty"`
}

// EnvironmentVariable 环境变量
type EnvironmentVariable struct {
	ID    string `yaml:"id"`
	Name  string `yaml:"name"`
	Value string `yaml:"value"`
	Type  string `yaml:"type"`
}

// Generate 生成 DSL
func (g *Generator) Generate(spec *WorkflowSpec) (*WorkflowDSL, error) {
	// 创建 DSL 结构
	dsl := &WorkflowDSL{
		Version: g.version,
		Kind:    "app",
		App: AppInfo{
			Name:           spec.Name,
			Mode:           spec.Mode,
			Description:    spec.Description,
			Icon:           spec.Icon,
			IconBackground: spec.IconBackground,
		},
		Workflow: WorkflowInfo{
			Graph: WorkflowGraph{
				Nodes: []Node{},
				Edges: []Edge{},
			},
			Features:             spec.Features,
			EnvironmentVariables: spec.EnvironmentVariables,
		},
		Dependencies: spec.Dependencies,
	}
	
	// 生成节点
	for i, nodeSpec := range spec.Nodes {
		node := Node{
			ID:   nodeSpec.ID,
			Type: nodeSpec.Type,
			Position: Position{
				X:    float64(i * 300), // 简单的自动布局
				Y:    100,
				Zoom: 1.0,
			},
			Data: nodeSpec.Data,
		}
		dsl.Workflow.Graph.Nodes = append(dsl.Workflow.Graph.Nodes, node)
	}
	
	// 生成边
	for _, edgeSpec := range spec.Edges {
		edge := Edge{
			ID:           edgeSpec.ID,
			Source:       edgeSpec.Source,
			Target:       edgeSpec.Target,
			SourceHandle: edgeSpec.SourceHandle,
			TargetHandle: edgeSpec.TargetHandle,
		}
		dsl.Workflow.Graph.Edges = append(dsl.Workflow.Graph.Edges, edge)
	}
	
	return dsl, nil
}

// ToYAML 转换为 YAML 字符串
func (g *Generator) ToYAML(dsl *WorkflowDSL) (string, error) {
	data, err := yaml.Marshal(dsl)
	if err != nil {
		return "", fmt.Errorf("failed to marshal DSL to YAML: %w", err)
	}
	return string(data), nil
}

// WorkflowSpec 工作流规格（输入）
type WorkflowSpec struct {
	Name                 string
	Mode                 string // "workflow" or "agent-chat"
	Description          string
	Icon                 string
	IconBackground       string
	Nodes                []NodeSpec
	Edges                []EdgeSpec
	Features             map[string]interface{}
	EnvironmentVariables []EnvironmentVariable
	Dependencies         map[string]interface{}
}

// NodeSpec 节点规格
type NodeSpec struct {
	ID   string
	Type string
	Data map[string]interface{}
}

// EdgeSpec 边规格
type EdgeSpec struct {
	ID           string
	Source       string
	Target       string
	SourceHandle string
	TargetHandle string
}
