package domain

import "fmt"

type Violation struct {
	Code    string `json:"code"`
	Field   string `json:"field,omitempty"`
	Message string `json:"message"`
}

func (v *Violation) Error() string { return v.Message }
func invalid(code, field, msg string) *Violation {
	return &Violation{Code: code, Field: field, Message: msg}
}
func gate(c *Case, allowed ...Status) error {
	if c.Status == StatusArchived {
		return invalid("case_archived", "status", "案件已封存，只允许完整性读取")
	}
	for _, s := range allowed {
		if c.Status == s {
			return nil
		}
	}
	return invalid("invalid_gate", "status", fmt.Sprintf("当前状态 %s 不允许该操作", c.Status))
}
func required(v, field, label string) error {
	if v == "" {
		return invalid("required", field, label+"不能为空")
	}
	return nil
}
