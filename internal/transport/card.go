package transport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
)

// ApprovalCard 审批卡片结构
type ApprovalCard struct {
	SessionID  string
	MsgID      string
	Content    string
	ApprovalID string
}

// buildApprovalCard 构建飞书交互式审批卡片 JSON
func buildApprovalCard(card ApprovalCard) string {
	payload := map[string]interface{}{
		"schema": "2.0",
		"header": map[string]interface{}{
			"title": map[string]interface{}{
				"tag":     "plain_text",
				"content": "需要审批",
			},
			"template": "red",
		},
		"elements": []map[string]interface{}{
			{
				"tag": "div",
				"text": map[string]interface{}{
					"tag":     "plain_text",
					"content": fmt.Sprintf("会话: %s\n内容: %s", card.SessionID, card.Content),
				},
			},
			{
				"tag": "action",
				"actions": []map[string]interface{}{
					{
						"tag": "button",
						"text": map[string]interface{}{
							"tag":     "plain_text",
							"content": "允许",
						},
						"type":  "primary",
						"value": map[string]string{"decision": "approved", "session_id": card.SessionID, "approval_id": card.ApprovalID},
					},
					{
						"tag": "button",
						"text": map[string]interface{}{
							"tag":     "plain_text",
							"content": "拒绝",
						},
						"type":  "danger",
						"value": map[string]string{"decision": "rejected", "session_id": card.SessionID, "approval_id": card.ApprovalID},
					},
				},
			},
		},
	}
	b, _ := json.Marshal(payload)
	return string(b)
}

// sendApprovalCardInteractive 发送交互式审批卡片
func (t *Transport) sendApprovalCardInteractive(chatID, sessionID, approvalID, content string) (string, error) {
	token, err := t.getAccessToken()
	if err != nil {
		return "", err
	}

	cardJSON := buildApprovalCard(ApprovalCard{
		SessionID:  sessionID,
		Content:    content,
		ApprovalID: approvalID,
	})

	payload := map[string]interface{}{
		"receive_id": chatID,
		"content":    cardJSON,
		"msg_type":   "interactive",
	}

	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest("POST", "https://open.feishu.cn/open-apis/im/v1/messages", bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	q := req.URL.Query()
	q.Add("receive_id_type", "chat_id")
	req.URL.RawQuery = q.Encode()

	resp, err := t.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var result struct {
		Code int `json:"code"`
		Data struct {
			MessageID string `json:"message_id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	if result.Code != 0 {
		return "", fmt.Errorf("feishu api error: code=%d", result.Code)
	}
	return result.Data.MessageID, nil
}

// updateApprovalCard 更新审批卡片状态（如已处理）
func (t *Transport) updateApprovalCard(msgID, decision, reason string) error {
	token, err := t.getAccessToken()
	if err != nil {
		return err
	}

	statusText := "已拒绝"
	color := "red"
	if decision == "approved" {
		statusText = "已通过"
		color = "green"
	}

	elements := []map[string]interface{}{
		{
			"tag": "div",
			"text": map[string]interface{}{
				"tag":     "plain_text",
				"content": fmt.Sprintf("审批状态: %s", statusText),
			},
		},
	}
	if decision == "rejected" && reason != "" {
		elements = append(elements, map[string]interface{}{
			"tag": "div",
			"text": map[string]interface{}{
				"tag":     "plain_text",
				"content": fmt.Sprintf("拒绝原因: %s", reason),
			},
		})
	}

	payload := map[string]interface{}{
		"content": map[string]interface{}{
			"schema": "2.0",
			"header": map[string]interface{}{
				"title": map[string]interface{}{
					"tag":     "plain_text",
					"content": fmt.Sprintf("审批状态: %s", statusText),
				},
				"template": color,
			},
			"elements": elements,
		},
	}

	data, _ := json.Marshal(payload)
	req, _ := http.NewRequest("PATCH",
		fmt.Sprintf("https://open.feishu.cn/open-apis/interactive/v1/card/%s", msgID),
		bytes.NewReader(data))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	return nil
}
