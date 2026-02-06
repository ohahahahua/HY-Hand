package dsl

import (
	"fmt"
)

// Validator DSL 验证器
type Validator struct{}

// NewValidator 创建验证器
func NewValidator() *Validator {
	return &Validator{}
}

// Validate 验证 DSL
func (v *Validator) Validate(dsl *WorkflowDSL) error {
	// 验证应用信息
	if err := v.validateApp(&dsl.App); err != nil {
		return fmt.Errorf("app validation failed: %w", err)
	}
	
	// 验证工作流
	if err := v.validateWorkflow(&dsl.Workflow); err != nil {
		return fmt.Errorf("workflow validation failed: %w", err)
	}
	
	return nil
}

func (v *Validator) validateApp(app *AppInfo) error {
	if app.Name == "" {
		return fmt.Errorf("app name is required")
	}
	
	if app.Mode != "workflow" && app.Mode != "agent-chat" && app.Mode != "chat" && app.Mode != "completion" {
		return fmt.Errorf("invalid app mode: %s", app.Mode)
	}
	
	return nil
}

func (v *Validator) validateWorkflow(workflow *WorkflowInfo) error {
	// 验证节点
	if len(workflow.Graph.Nodes) == 0 {
		return fmt.Errorf("workflow must have at least one node")
	}
	
	// 检查是否有 start 节点
	hasStart := false
	nodeIDs := make(map[string]bool)
	
	for _, node := range workflow.Graph.Nodes {
		if node.ID == "" {
			return fmt.Errorf("node id is required")
		}
		
		if nodeIDs[node.ID] {
			return fmt.Errorf("duplicate node id: %s", node.ID)
		}
		nodeIDs[node.ID] = true
		
		if node.Type == "start" {
			hasStart = true
		}
		
		if node.Type == "" {
			return fmt.Errorf("node type is required for node %s", node.ID)
		}
	}
	
	if !hasStart {
		return fmt.Errorf("workflow must have a start node")
	}
	
	// 验证边
	for _, edge := range workflow.Graph.Edges {
		if edge.Source == "" || edge.Target == "" {
			return fmt.Errorf("edge source and target are required")
		}
		
		// 检查源节点和目标节点是否存在
		if !nodeIDs[edge.Source] {
			return fmt.Errorf("edge source node not found: %s", edge.Source)
		}
		
		if !nodeIDs[edge.Target] {
			return fmt.Errorf("edge target node not found: %s", edge.Target)
		}
	}
	
	return nil
}

// ValidateGraph 验证图的连通性和循环
func (v *Validator) ValidateGraph(dsl *WorkflowDSL) error {
	// TODO: 实现图的连通性检查
	// TODO: 实现循环检测（如果不允许循环）
	// TODO: 检查所有节点是否可达
	
	return nil
}
